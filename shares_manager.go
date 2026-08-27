package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/openziti/sdk-golang/ziti/edge"
	"github.com/openziti/zrok/v2/environment/env_core"
	"github.com/openziti/zrok/v2/rest_server_zrok/operations/share"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

type ShareRoutineMessage struct {
	runAttempt uint
	error      error
	message    string
}

type RunAttempt = uint

type ShareRoutineState struct {
	mu sync.Mutex
	wg sync.WaitGroup

	shareState shareState
	lastError  error
	// messages sent out by the share routine
	messages chan ShareRoutineMessage
	share    *share.Share
	Config   ManagedShareRequestConfig
	// closed to request the current run to stop
	shutdownSignalQueue chan struct{}
	// run attempt for currently running share, 0 if not running
	currentRunAttempt RunAttempt
	lastRunAttempt    RunAttempt
}

func InitShareState(config ManagedShareRequestConfig) ShareRoutineState {
	return ShareRoutineState{
		shareState: NotRunning,
		messages:   make(chan ShareRoutineMessage, 32),
		Config:     config,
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
	state.shareState = Starting
	state.shutdownSignalQueue = make(chan struct{})

	state.wg.Add(1)
	go state.run(root, currentRunAttempt, state.shutdownSignalQueue)
	return nil
}

func (state *ShareRoutineState) Stop() {
	state.mu.Lock()
	shutdownSignal := state.shutdownSignalQueue
	state.mu.Unlock()

	if shutdownSignal != nil {
		close(shutdownSignal)
	}
	state.wg.Wait()
}

func (state *ShareRoutineState) run(
	root env_core.Root,
	currentRunAttempt RunAttempt,
	shutdownSignalQueue <-chan struct{},
) {
	defer state.wg.Done()

	messageChannel := state.messages

	shareConfig := state.Config.ShareRequest
	proxyTarget := shareConfig.Target
	shr, err := sdk.CreateShare(root, &shareConfig)

	doCleanUp := func(err error) bool {
		state.mu.Lock()
		defer state.mu.Unlock()

		if currentRunAttempt != state.currentRunAttempt {
			return false
		}
		messageChannel <- ShareRoutineMessage{
			runAttempt: currentRunAttempt,
			error:      err,
		}
		state.lastError = err
		if err != nil {
			state.shareState = Error
		} else {
			state.shareState = NotRunning
		}
		state.currentRunAttempt = 0
		state.shutdownSignalQueue = nil
		return true
	}

	if err != nil {
		doCleanUp(err)
		return
	}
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
		state.shareState = Running
	}
	state.mu.Unlock()

	listenerDone := make(chan struct{})
	defer close(listenerDone)
	go func() {
		select {
		case <-shutdownSignalQueue:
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

	messageChannel <- ShareRoutineMessage{
		runAttempt: currentRunAttempt,
		message: fmt.Sprintf(
			"routine started (attempt %v)", currentRunAttempt,
		),
	}

	log.Printf(
		"share routine started for %s (attempt %v)",
		state.Config.UniqueName, currentRunAttempt,
	)

	for {
		select {
		case <-shutdownSignalQueue:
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
				case <-shutdownSignalQueue:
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
		default:
			_ = c.Close()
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
}

func (manager *ShareStateManager) CountShares() int {
	return len(manager.Shares)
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
		shareState := InitShareState(shareRequest)
		stateManager.Shares[uniqueName] = &shareState
		if err := shareState.Start(root); err != nil {
			log.Printf("unable to start share %s: %v", uniqueName, err)
		}
	}

	numShares := len(stateManager.Shares)
	log.Printf("ShareStateManager initialized with %d shares", numShares)
	return &stateManager
}

func (manager *ShareStateManager) run() {
}
