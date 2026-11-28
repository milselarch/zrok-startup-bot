package main

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/openziti/zrok/v2/environment/env_core"
)

/*
TODO:
	- send share token in Markdown
	- add cli tool to create zrok shares
	- add command to start, stop, restart share
	- include date of last share state update
	- share token encryption / decryption
*/

type ShareStateManager struct {
	// zrok root config info
	Root    env_core.Root
	Shares  map[string]*ShareRoutineState
	Configs map[string]config.ManagedShareRequestConfig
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

func (manager *ShareStateManager) lookupShareState(
	shareName string,
) *ShareRoutineState {
	return manager.Shares[shareName]
}

func (manager *ShareStateManager) LookupFreeShareState(
	shareName string,
) (*ShareRoutineState, error) {
	shareState := manager.lookupShareState(shareName)
	if shareState == nil {
		return nil, errors.New(fmt.Sprintf(
			"share with name [%s] not found", shareName,
		))
	}
	if shareState.GetIsLifecycleLockHeld() {
		prettyShareState := shareState.GetPrettyShareStatus()
		// TODO: reply that we're locked, as well as share state
		return nil, errors.New(fmt.Sprintf(
			"share [%s] is currently busy (%s), try again later",
			shareName, prettyShareState,
		))
	}
	return shareState, nil
}

func CreateShareStateManager(
	root env_core.Root, _config config.EditableConfig,
) *ShareStateManager {
	stateManager := ShareStateManager{
		Shares:  make(map[string]*ShareRoutineState),
		Configs: make(map[string]config.ManagedShareRequestConfig),
	}
	shareRequests := _config.ShareRequests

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

		shareState := InitShareState(shareRequest, root)
		stateManager.Shares[uniqueName] = &shareState
		if !shareRequest.IsRunOnStart() {
			// share is registered but not started; it can be started
			// on demand via /start <unique_name>
			log.Printf(
				"share %s has run_on_start set to false, not starting it",
				uniqueName,
			)
			continue
		}
		if err := shareState.Start(); err != nil {
			log.Printf("unable to start share %s: %v", uniqueName, err)
		}
		time.Sleep(500 * time.Millisecond) // stagger auth requests
	}

	numShares := len(stateManager.Shares)
	log.Printf("ShareStateManager initialized with %d shares", numShares)
	return &stateManager
}
