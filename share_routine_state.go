package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/lithammer/dedent"
	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/milselarch/zrok-startup-bot/tools/formatting"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"
	"github.com/openziti/sdk-golang/ziti/edge"
	"github.com/openziti/zrok/v2/environment/env_core"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

type RunAttempt = uint

type ShareRoutineState struct {
	// zrok root config info
	Root env_core.Root

	// used to make sure only 1 goroutine is starting / stopping / restarting
	//  the share routine state at any one time
	lifecycleMu  sync.Mutex
	isRestarting bool
	// a lock for reading / writing share routine state
	mu sync.Mutex
	wg sync.WaitGroup

	shareStateStatus zrok_validators.ShareStateStatus
	lastError        error
	// messages sent out by the share routine
	messages chan ShareRoutineMessage
	share    *sdk.Share
	Config   config.ManagedShareRequestConfig
	// context to debounce requests for the current run to stop
	cancelRun context.CancelFunc
	// run attempt of the currently running share, 0 if not running
	currentRunAttempt RunAttempt
	lastRunAttempt    RunAttempt
}

func (state *ShareRoutineState) GetShareName() string {
	return state.Config.UniqueName
}

func (state *ShareRoutineState) GetShareStatus() zrok_validators.ShareStateStatus {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.shareStateStatus
}

func (state *ShareRoutineState) GetPrettyShareStatus() string {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.prettyShareStatusLocked()
}

func (state *ShareRoutineState) prettyShareStatusLocked() string {
	prettyShareStatus := formatting.UpperSnakeToCamel(string(state.shareStateStatus))
	if state.isRestarting {
		prettyShareStatus = fmt.Sprintf("Restarting - %s", prettyShareStatus)
	}
	return prettyShareStatus
}

func (state *ShareRoutineState) GetIsLifecycleLockHeld() bool {
	// stupid language doesn't have a way of checking if mutex is held,
	// so we just acquire it and return true if acquisition succeeds
	if state.lifecycleMu.TryLock() {
		defer state.lifecycleMu.Unlock()
		return false
	}
	return true
}

func (state *ShareRoutineState) ApplyConditionalEncryption(
	plaintext string,
) (string, error) {
	return state.Config.ApplyConditionalEncryption(plaintext)
}

func (state *ShareRoutineState) ResolveShareTokenLocked() string {
	if state.share == nil {
		return ""
	}
	return state.share.Token
}

func (state *ShareRoutineState) ResolveShareToken() string {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.ResolveShareTokenLocked()
}

func InitShareState(
	_config config.ManagedShareRequestConfig, root env_core.Root,
) ShareRoutineState {
	return ShareRoutineState{
		Root:             root,
		shareStateStatus: zrok_validators.NotRunningStatus,
		messages:         make(chan ShareRoutineMessage, 32),
		Config:           _config,
	}
}

func (state *ShareRoutineState) GetPlainStateMessage() string {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.GetStateMessageLocked()
}

func (state *ShareRoutineState) GetStateMessageLocked() string {
	msg := fmt.Sprintf(`
		Share '%s' [Run Attempt: %d]
		State: %s
		Share Token: %s
		Target: %v
		Run On Start: %v
	`,
		state.Config.UniqueName,
		state.currentRunAttempt,
		state.shareStateStatus,
		state.ResolveShareTokenLocked(),
		state.Config.Target,
		state.Config.IsRunOnStart(),
	)
	return strings.Trim(dedent.Dedent(msg), "\n")
}

func (state *ShareRoutineState) GetMarkdownStateMessage() string {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.GetMarkdownStateMessageLocked()
}

func (state *ShareRoutineState) GetMarkdownStateMessageLocked() string {
	esc := func(v any) string {
		return tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, fmt.Sprint(v))
	}

	token := state.ResolveShareTokenLocked()
	conditionallyEncryptedToken, encryptErr := state.ApplyConditionalEncryption(token)
	fmt.Println(fmt.Sprintf(
		"conditionallyEncryptedToken %s token %s err %s",
		conditionallyEncryptedToken, token, encryptErr,
	))

	tokenEncrypted := conditionallyEncryptedToken != token
	if encryptErr != nil {
		fmt.Println("Failed to encrypt: " + encryptErr.Error())
	}

	shareTokenLabel := "Share Token: "
	if tokenEncrypted {
		shareTokenLabel = "Encrypted Share Token: "
	}
	tokenStr := "N/A"
	if (conditionallyEncryptedToken != "") && (encryptErr == nil) {
		tokenStr = formatting.MarkdownEscapeMonospace(conditionallyEncryptedToken)
	}

	lines := []string{
		fmt.Sprintf("Share %s",
			formatting.MarkdownEscapeMonospace(state.Config.UniqueName),
		),
		fmt.Sprintf(
			"\\[Run Attempt: %s\\]",
			esc(state.currentRunAttempt),
		),
		"State: " + esc(state.shareStateStatus),
		shareTokenLabel + tokenStr,
		"Target: " + esc(state.Config.Target),
		"Run On Start: " + esc(state.Config.IsRunOnStart()),
	}
	return strings.Join(lines, "\n")
}

func (state *ShareRoutineState) popMessages() []ShareRoutineMessage {
	state.mu.Lock()
	defer state.mu.Unlock()

	messages := make([]ShareRoutineMessage, 0, len(state.messages))
	for {
		select {
		case msg := <-state.messages:
			messages = append(messages, msg)
		default:
			return messages
		}
	}
}

func (state *ShareRoutineState) setRestarting(v bool) {
	state.mu.Lock()
	state.isRestarting = v
	state.mu.Unlock()
}

func (state *ShareRoutineState) Start() error {
	state.lifecycleMu.Lock()
	defer state.lifecycleMu.Unlock()
	return state.start()
}

func (state *ShareRoutineState) Stop() {
	state.lifecycleMu.Lock()
	defer state.lifecycleMu.Unlock()
	state.stop() // current Stop body
}

func (state *ShareRoutineState) Restart() error {
	state.lifecycleMu.Lock()
	defer state.lifecycleMu.Unlock()

	state.setRestarting(true)
	defer state.setRestarting(false)

	state.stop()
	return state.start()
}

func (state *ShareRoutineState) start() error {
	// this is private because we don't hold lifecycleMu
	state.mu.Lock()
	defer state.mu.Unlock()

	if state.currentRunAttempt > 0 {
		return fmt.Errorf(
			"cannot spawn new run while share [%s] is running",
			state.GetShareName(),
		)
	}

	root := state.Root
	currentRunAttempt := state.lastRunAttempt + 1

	state.currentRunAttempt = currentRunAttempt
	state.lastRunAttempt = currentRunAttempt
	state.lastError = nil
	state.shareStateStatus = zrok_validators.StartingStatus

	ctx, cancel := context.WithCancel(context.Background())
	state.cancelRun = cancel
	state.wg.Add(1)
	go state.run(ctx, root, currentRunAttempt)
	return nil
}

func (state *ShareRoutineState) stop() {
	// this is private because we don't hold lifecycleMu
	state.mu.Lock()
	cancel := state.cancelRun
	state.mu.Unlock()
	if cancel != nil {
		cancel() // safe to call multiple times
	}
	state.wg.Wait()
}

func (state *ShareRoutineState) run(
	ctx context.Context,
	root env_core.Root,
	currentRunAttempt RunAttempt,
) {
	defer state.wg.Done()
	messageChannel := state.messages
	messageProducer := RunAttemptMessageFactory{runAttempt: currentRunAttempt}
	shareName := state.GetShareName()

	doCleanUp := func(err error) bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		if currentRunAttempt != state.currentRunAttempt {
			return false
		}

		var cleanupMessage ShareRoutineMessage
		if err == nil {
			cleanupMessage = messageProducer.NewSuccess(
				fmt.Sprintf("Share [%s] has been stopped", shareName),
			)
		} else {
			cleanupMessage = messageProducer.NewError(err)
		}

		select {
		case messageChannel <- cleanupMessage:
			break
		default:
			log.Printf("Failed to send cleanup message: %s", cleanupMessage)
		}

		// messageChannel <- cleanupMessage
		log.Printf(
			"share routine cleanup for %v (attempt %v):",
			cleanupMessage, currentRunAttempt,
		)

		state.lastError = err
		if err != nil {
			state.shareStateStatus = zrok_validators.ErrorStatus
		} else {
			state.shareStateStatus = zrok_validators.NotRunningStatus
		}
		state.currentRunAttempt = 0
		state.share = nil
		return true
	}

	shareConfig, validateErr := state.Config.ToShareRequest()
	if validateErr != nil {
		doCleanUp(validateErr)
		return
	} else if shareConfig == nil {
		log.Panic("SHARE_CONFIG SHOULD NOT BE NIL")
	}

	proxyTarget := shareConfig.Target
	shr, createErr := sdk.CreateShare(root, shareConfig)
	if createErr != nil {
		doCleanUp(createErr)
		return
	}

	state.mu.Lock()
	state.share = shr
	state.mu.Unlock()

	defer func() {
		err := sdk.DeleteShare(root, shr)
		doCleanUp(err)
	}()

	conn, err := sdk.NewListener(shr.Token, root)
	if err != nil {
		doCleanUp(err)
		return
	}

	state.mu.Lock()
	if currentRunAttempt == state.currentRunAttempt {
		state.shareStateStatus = zrok_validators.RunningStatus
	}
	state.mu.Unlock()

	listenerDone := make(chan struct{})
	defer close(listenerDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-listenerDone:
		}
	}()

	defer func(conn edge.Listener) {
		err := conn.Close()
		if err != nil {
			log.Printf("error closing connection: %v", err)
		}
	}(conn)

	messageChannel <- messageProducer.NewSuccess("routine started")
	log.Printf(
		"share routine started for share [%s]",
		state.Config.UniqueName,
	)

	for {
		select {
		case <-ctx.Done():
			// read from shutdown signals queue if there is data
			doCleanUp(fmt.Errorf(
				"shutdown requested for attempt %v", currentRunAttempt,
			))
			return
		default:
		}

		c, err := conn.Accept()
		if err != nil {
			// ctx.Err() will return context.Canceled if a context cancel was requested
			cancelRequested := ctx.Err() != nil
			if cancelRequested {
				// run cleanup without reporting errors,
				// since routine cancellation was requested by the user
				doCleanUp(nil)
				return
			}
			if errors.Is(err, net.ErrClosed) {
				log.Printf("listener closed for %s", state.Config.UniqueName)
				doCleanUp(err)
				return
			}
			if ne, ok := errors.AsType[net.Error](err); ok && ne.Temporary() {
				log.Printf("temporary accept error: %v", err)
				time.Sleep(200 * time.Millisecond)
				continue
			}
			doCleanUp(err)
			return
		}

		switch state.Config.BackendMode {
		case sdk.TcpTunnelBackendMode:
			go proxyConnTCP(c, proxyTarget)
		case sdk.UdpTunnelBackendMode:
			go proxyConnUDP(c, proxyTarget)
		case sdk.WebBackendMode, sdk.ProxyBackendMode:
			go func(conn net.Conn) {
				if err := serveHTTPProxy(
					&singleHTTPConnListener{Conn: conn}, proxyTarget,
				); err != nil {
					log.Printf(
						"http backend %s failed: %v",
						state.Config.BackendMode, err,
					)
					_ = conn.Close()
				}
			}(c)
		default:
			_ = c.Close()
			doCleanUp(fmt.Errorf(
				"unsupported backend mode %q for share %s",
				state.Config.BackendMode,
				state.Config.UniqueName,
			))
			log.Printf(
				"unsupported backend mode %q for share %s",
				state.Config.BackendMode,
				state.Config.UniqueName,
			)
		}
	}
}
