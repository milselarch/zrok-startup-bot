package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"

	"github.com/openziti/zrok/v2/sdk/golang/sdk"
	"gopkg.in/yaml.v2"
)

type ManagedShareRequestConfig struct {
	UniqueName  string          `yaml:"unique_name"`
	BackendMode sdk.BackendMode `yaml:"backend_mode"`
	ShareMode   sdk.ShareMode   `yaml:"share_mode"`
	Target      string          `yaml:"target"`
	Enabled     bool            `yaml:"enabled"`
}

func (c ManagedShareRequestConfig) toShareRequest() sdk.ShareRequest {
	return sdk.ShareRequest{
		UniqueName:  c.UniqueName,
		BackendMode: c.BackendMode,
		ShareMode:   c.ShareMode,
		Target:      c.Target,
	}
}

type EditableConfig struct {
	Version           string                      `yaml:"version"`
	ShareRequests     []ManagedShareRequestConfig `yaml:"share_requests"`
	ChatWhitelist     []int64                     `yaml:"chat_whitelist"`
	TelegramBotSecret string                      `yaml:"telegram_bot_secret"`
}

func GenerateNewConfig() EditableConfig {
	return EditableConfig{
		Version:       constants.CurrentVersion,
		ShareRequests: []ManagedShareRequestConfig{},
		ChatWhitelist: []int64{},
	}
}

// LoadTelegramBotSecret reads just the bot secret from the config file so the
// CLI helpers work even when unrelated share requests in the file are invalid.
func LoadTelegramBotSecret() (string, error) {
	configFile, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", constants.ConfigPath, err)
	}
	var config EditableConfig
	if err := yaml.Unmarshal(configFile, &config); err != nil {
		return "", fmt.Errorf("parse %s: %w", constants.ConfigPath, err)
	}
	return strings.TrimSpace(config.TelegramBotSecret), nil
}

func InitializeConfig() EditableConfig {
	configFile, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// config file does not exist (not initialized)
			log.Println(constants.ConfigPath + " does not exist")
			defaultConfig := GenerateNewConfig()
			configFile, err = yaml.Marshal(defaultConfig)
			log.Printf("created default at %s", constants.ConfigPath)
			err = os.WriteFile(constants.ConfigPath, configFile, 0644)
			if err != nil {
				log.Panic(err)
			}
		} else {
			// some other read error (permissions, I/O, etc.)
			log.Panic(err)
		}
	}
	var config EditableConfig
	if err := yaml.Unmarshal(configFile, &config); err != nil {
		log.Fatal(err)
	}
	for i, shareRequest := range config.ShareRequests {
		if strings.TrimSpace(shareRequest.UniqueName) == "" {
			log.Panicf(
				"share request at index %d has empty unique name: %+v",
				i, shareRequest,
			)
		}
	}
	return config
}
