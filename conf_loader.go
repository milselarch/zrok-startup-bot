package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"time"

	"github.com/openziti/sdk-golang/ziti/edge"
	"github.com/openziti/zrok/v2/environment/env_core"
	"github.com/openziti/zrok/v2/rest_server_zrok/operations/share"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

type ManagedShareRequestConfig struct {
	sdk.ShareRequest
	Enabled bool
}

type EditableConfig struct {
	Version       string                      `json:"version"`
	ShareRequests []ManagedShareRequestConfig `json:"share_requests"`
	ChatWhitelist []string                    `json:"chat_whitelist"`
}

func GenerateNewConfig() EditableConfig {
	return EditableConfig{
		Version:       CurrentVersion,
		ShareRequests: []ManagedShareRequestConfig{},
		ChatWhitelist: []string{},
	}
}

type ShareRoutineMessage struct {
	runAttempt uint
	error      error
	message    string
}

type RunAttempt = uint

type ShareRoutineState struct {
	shareState shareState
	lastError  error
	// messages sent out by the share routine
	messages chan ShareRoutineMessage
	share    *share.Share
	Config   ManagedShareRequestConfig
	// signals to the share routine to shut it down
	shutdownSignals chan RunAttempt
	// run attempt for currently running share, 0 if not running
	currentRunAttempt RunAttempt
	lastRunAttempt    RunAttempt
}

func InitShareState(config ManagedShareRequestConfig) ShareRoutineState {
	return ShareRoutineState{
		shareState: NotRunning,
		messages:   make(chan ShareRoutineMessage),
		Config:     config,
	}
}
func (state *ShareRoutineState) run(
	root env_core.Root,
) {
	messageChannel := state.messages
	if state.currentRunAttempt > 0 {
		messageChannel <- ShareRoutineMessage{
			error: fmt.Errorf(
				"cannot spawn new run while run %v is running",
				state.currentRunAttempt,
			),
		}
		return
	}

	currentRunAttempt := state.lastRunAttempt + 1
	state.currentRunAttempt = currentRunAttempt
	state.lastRunAttempt = currentRunAttempt
	state.lastError = nil

	shareConfig := state.Config.ShareRequest
	proxyTarget := shareConfig.Target
	shr, err := sdk.CreateShare(root, &shareConfig)

	doCleanUp := func(err error) bool {
		if currentRunAttempt != state.currentRunAttempt {
			return false
		}
		messageChannel <- ShareRoutineMessage{
			runAttempt: currentRunAttempt,
			error:      err,
		}
		state.lastError = err
		state.currentRunAttempt = 0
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

	for {
		if state.currentRunAttempt != currentRunAttempt {
			// a new routine has started
			doCleanUp(errors.New(fmt.Sprintf(
				"new routine started, stopping %v", currentRunAttempt,
			)))
			return
		}
		select {
		case shutdownRunAttempt := <-state.shutdownSignals:
			if shutdownRunAttempt == currentRunAttempt {
				doCleanUp(errors.New(fmt.Sprintf(
					"shutdown requested for attempt %v", currentRunAttempt,
				)))
				return
			}
		default:
			// no shutdown signal sent
		}

		c, err := conn.Accept()
		if err != nil {
			// Listener closed
			if errors.Is(err, net.ErrClosed) {
				log.Printf("listener closed for %s", state.Config.UniqueName)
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
		go shareState.run(root)
	}

	return &stateManager
}

func (manager *ShareStateManager) run() {
}
