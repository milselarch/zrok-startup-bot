package main

import (
	"github.com/openziti/zrok/v2/rest_server_zrok/operations/share"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

type ManagedShareRequestConfig struct {
	sdk.ShareRequest
	Enabled bool
}

type EditableConfig struct {
	ShareRequests []ManagedShareRequestConfig `json:"share_requests"`
	ChatWhitelist []string                    `json:"chat_whitelist"`
}

type RunningShareInfo struct {
	ShareState shareState
	Share      share.Share
	Config     ManagedShareRequestConfig
}

type ShareStateManager struct {
	Shares  map[string]*RunningShareInfo
	Configs map[string]ManagedShareRequestConfig
}
