package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/milselarch/zrok-startup-bot/pkg/constants"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"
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

func (c ManagedShareRequestConfig) ValidateConfig() error {
	if c.UniqueName == "" {
		return fmt.Errorf(
			"unique_name cannot be empty (share request: %v)", c,
		)
	}

	uniqueShareName := c.UniqueName
	if !zrok_validators.IsValidBackendMode(string(c.BackendMode)) {
		return fmt.Errorf("share request [%s] has invalid backend_mode %q (valid: %v)",
			uniqueShareName, c.BackendMode,
			zrok_validators.ValidBackendModes(),
		)
	}
	if !zrok_validators.IsValidShareMode(string(c.ShareMode)) {
		return fmt.Errorf("share request [%s] has invalid share_mode %q (valid: %v)",
			uniqueShareName, c.ShareMode,
			zrok_validators.ValidShareModes(),
		)
	}
	if err := zrok_validators.ValidateTarget(c.BackendMode, c.Target); err != nil {
		return fmt.Errorf(
			"share %s has invalid target: %w",
			uniqueShareName, err,
		)
	}
	return nil
}

func (c ManagedShareRequestConfig) toShareRequest() (*sdk.ShareRequest, error) {
	if validateErr := c.ValidateConfig(); validateErr != nil {
		return nil, validateErr
	}
	shareRequest := sdk.ShareRequest{
		UniqueName:  c.UniqueName,
		BackendMode: c.BackendMode,
		ShareMode:   c.ShareMode,
		Target:      c.Target,
	}
	return &shareRequest, nil
}

type EditableConfig struct {
	Version                     string                      `yaml:"version"`
	ShareRequests               []ManagedShareRequestConfig `yaml:"share_requests"`
	ChatWhitelist               []int64                     `yaml:"chat_whitelist"`
	TelegramBotSecret           string                      `yaml:"telegram_bot_secret"`
	DisableShareTokenEncryption bool                        `yaml:"disable_share_token_encryption"`
	ShareTokenEncryptionKey     string                      `yaml:"share_token_encryption_key"`
}

func ConfigInit() EditableConfig {
	configFile, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// config file does not exist (not initialized)
			log.Println(constants.ConfigPath + " does not exist")
			defaultConfig := config.GenerateNewConfig()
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
	var _config EditableConfig
	if err := yaml.Unmarshal(configFile, &_config); err != nil {
		log.Fatal(err)
	}
	for i, shareRequestConfig := range _config.ShareRequests {
		if validateErr := shareRequestConfig.ValidateConfig(); validateErr != nil {
			log.Println(fmt.Errorf("share request at index %d failed validation", i))
			log.Panicf(validateErr.Error())
		}
		if strings.TrimSpace(shareRequestConfig.UniqueName) == "" {
			log.Panicf(
				"share request at index %d has empty unique name: %+v",
				i, shareRequestConfig,
			)
		}
	}
	return _config
}
