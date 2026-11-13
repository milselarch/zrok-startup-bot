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
	"github.com/milselarch/zrok-startup-bot/tools/markdown"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"
	"github.com/openziti/sdk-golang/ziti/edge"
	"github.com/openziti/zrok/v2/environment/env_core"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

/*
TODO:
	- send share token in Markdown
	- add cli tool to create zrok shares
	- add command to start, stop, restart share
	- include date of last share state update
	- share token encryption / decryption
*/

func (m ShareRoutineMessage) String() string {
	parts := make([]string, 0, 2)
	if m.message != "" {
		parts = append(parts, m.message)
	}
	if m.error != nil {
		parts = append(parts, fmt.Sprintf("error: %v", m.error))
	}

	body := "<empty>"
	if len(parts) > 0 {
		body = strings.Join(parts, "; ")
	}

	return fmt.Sprintf(
		"[attempt=%d] %s",
		m.runAttempt, body,
	)
}

type RunAttempt = uint

type ShareRoutineState struct {
	mu sync.Mutex
	wg sync.WaitGroup

	shareStateStatus zrok_validators.ShareStateStatus
	lastError        error
	// messages sent out by the share routine
	messages chan ShareRoutineMessage
	share    *sdk.Share
	Config   ManagedShareRequestConfig
	// closed to request the current run to stop
	cancelRun context.CancelFunc
	// run attempt for currently running share, 0 if not running
	currentRunAttempt RunAttempt
	lastRunAttempt    RunAttempt
}

func (state *ShareRoutineState) ResolveShareToken() string {
	if state.share == nil {
		return ""
	}
	return state.share.Token
}

func InitShareState(config ManagedShareRequestConfig) ShareRoutineState {
	return ShareRoutineState{
		shareStateStatus: zrok_validators.NotRunningStatus,
		messages:         make(chan ShareRoutineMessage, 32),
		Config:           config,
	}
}

func (state *ShareRoutineState) GetStateMessage() string {
	msg := fmt.Sprintf(`
		Share '%s' [Run Attempt: %d]
		State: %s
		Share Token: %s
		Target: %v
		Enabled: %v
	`,
		state.Config.UniqueName,
		state.currentRunAttempt,
		state.shareStateStatus,
		state.ResolveShareToken(),
		state.Config.Target,
		state.Config.Enabled,
	)
	// TODO: include share token and frontend endpoints if available
	msg = strings.Trim(dedent.Dedent(msg), "\n")
	return msg
}

func (state *ShareRoutineState) GetMarkdownStateMessage() string {
	esc := func(v any) string {
		return tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, fmt.Sprint(v))
	}

	token := state.ResolveShareToken()
	tokenStr := "N/A"
	if token != "" {
		tokenStr = markdown.EscapeMonospace(token)
	}

	lines := []string{
		fmt.Sprintf("Share %s",
			markdown.EscapeMonospace(state.Config.UniqueName),
		),
		fmt.Sprintf(
			"\\[Run Attempt: %s\\]",
			esc(state.currentRunAttempt),
		),
		"State: " + esc(state.shareStateStatus),
		"Share Token: " + tokenStr,
		"Target: " + esc(state.Config.Target),
		"Enabled: " + esc(state.Config.Enabled),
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

func (state *ShareRoutineState) Start(root env_core.Root) error {
	state.mu.Lock()
	defer state.mu.Unlock()

	if state.currentRunAttempt > 0 {
		return fmt.Errorf(
			"cannot spawn new run while run %v is running",
			state.currentRunAttempt,
		)
	}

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

func (state *ShareRoutineState) Stop() {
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

	doCleanUp := func(err error) bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		if currentRunAttempt != state.currentRunAttempt {
			return false
		}

		cleanupMessage := messageProducer.NewError(err)
		messageChannel <- cleanupMessage
		log.Printf(fmt.Sprintf(
			"share routine cleanup for %v (attempt %v):",
			cleanupMessage, currentRunAttempt,
		))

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

	shareConfig, validateErr := state.Config.toShareRequest()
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

	state.share = shr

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

	messageChannel <- messageProducer.NewSuccess(fmt.Sprintf(
		"routine started (attempt %v)", currentRunAttempt,
	))
	log.Printf(
		"share routine started for %s (attempt %v)",
		state.Config.UniqueName, currentRunAttempt,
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
			// Listener closed
			if errors.Is(err, net.ErrClosed) {
				select {
				case <-ctx.Done():
					// cleanup if we're being told to shut down anyway
					// after receiving connection data
					doCleanUp(nil)
				default:
					log.Printf("listener closed for %s", state.Config.UniqueName)
				}
				return
			}
			// network error: back off briefly and continue
			if ne, ok := errors.AsType[net.Error](err); ok && ne.Temporary() {
				log.Printf("temporary accept error: %v", err)
				time.Sleep(200 * time.Millisecond)
				continue
			}
			// stop run otherwise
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

type ShareStateManager struct {
	Shares  map[string]*ShareRoutineState
	Configs map[string]ManagedShareRequestConfig
	stopped bool
}

func (manager *ShareStateManager) CountShares() int {
	return len(manager.Shares)
}

func (manager *ShareStateManager) Stop() bool {
	if manager.stopped {
		return false
	}
	for _, shareState := range manager.Shares {
		shareState.Stop()
	}
	manager.stopped = true
	return true
}

func (manager *ShareStateManager) LookupShareState(
	shareName string,
) *ShareRoutineState {
	return manager.Shares[shareName]
}

func CreateShareStateManager(
	root env_core.Root, config EditableConfig,
) *ShareStateManager {
	stateManager := ShareStateManager{
		Shares:  make(map[string]*ShareRoutineState),
		Configs: make(map[string]ManagedShareRequestConfig),
	}
	shareRequests := config.ShareRequests

	for _, shareRequest := range shareRequests {
		name := shareRequest.UniqueName
		if _, exists := stateManager.Configs[name]; exists {
			log.Panic("duplicate share name: " + name)
		}
		stateManager.Configs[name] = shareRequest
	}
	for _, shareRequest := range shareRequests {
		uniqueName := shareRequest.UniqueName
		if strings.TrimSpace(uniqueName) == "" {
			log.Fatalf("share request has empty unique name: %+v", shareRequest)
		}

		shareState := InitShareState(shareRequest)
		stateManager.Shares[uniqueName] = &shareState
		if err := shareState.Start(root); err != nil {
			log.Printf("unable to start share %s: %v", uniqueName, err)
		}
		time.Sleep(500 * time.Millisecond) // stagger auth requests
	}

	numShares := len(stateManager.Shares)
	log.Printf("ShareStateManager initialized with %d shares", numShares)
	return &stateManager
}
