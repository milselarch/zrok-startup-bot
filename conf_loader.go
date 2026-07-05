package main

import (
	"fmt"
	"log"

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

type ShareRoutineState struct {
	ShareState shareState
	Error      error
	Share      share.Share
	Config     ManagedShareRequestConfig
	// run attempt for currently running share, 0 if not running
	CurrentRunAttempt uint
	LastRunAttempt    uint
}

type ShareStateManager struct {
	Shares  map[string]*ShareRoutineState
	Configs map[string]ManagedShareRequestConfig
}

func runShare(
	runAttempt uint,
	root env_core.Root,
	state *ShareRoutineState,
) {
	if state == nil {
		// TODO: handle this more gracefully?
		log.Panic(fmt.Sprintf(
			"ROUTINE STATE CANNOT BE EMPTY [%v]", runAttempt,
		))
	}

	shareConfig := state.Config
	shr, err := sdk.CreateShare(root, &shareConfig.ShareRequest)

	defer func() {
		if err := sdk.DeleteShare(root, shr); err != nil {
			panic(err)
		}
	}()
}

func CreateShareStateManager(
	root env_core.Root, config EditableConfig,
) *ShareStateManager {
	stateManager := ShareStateManager{
		Shares:  make(map[string]*ShareRoutineState),
		Configs: make(map[string]ManagedShareRequestConfig),
	}
	shareRequests := config.ShareRequests
	shareNamesMap := make([]string, len(shareRequests))

	for _, shareRequest := range shareRequests {
		name := shareRequest.UniqueName
		if _, exists := stateManager.Configs[name]; exists {
			log.Panic("duplicate share name: " + name)
		}
	}
	for _, shareRequest := range shareRequests {
		uniqueName := shareRequest.UniqueName
		stateManager.Configs[uniqueName] = shareRequest

		go r

		// TODO: create running share state
	}

	return &stateManager
}

func (manager *ShareStateManager) run() {
}
