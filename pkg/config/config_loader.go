package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
	"github.com/milselarch/zrok-startup-bot/tools"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"

	"github.com/openziti/zrok/v2/sdk/golang/sdk"
	"gopkg.in/yaml.v2"
)

type ManagedShareRequestConfig struct {
	UniqueName         string          `yaml:"unique_name"`
	BackendMode        sdk.BackendMode `yaml:"backend_mode"`
	ShareMode          sdk.ShareMode   `yaml:"share_mode"`
	Target             string          `yaml:"target"`
	RunOnStart         *bool           `yaml:"run_on_start"`
	tokenEncryptionKey string          `yaml:"token_encryption_key"`
}

func (config *ManagedShareRequestConfig) IsRunOnStart() bool {
	if config.RunOnStart == nil {
		return true
	}
	return *config.RunOnStart
}

func (config *ManagedShareRequestConfig) ValidateConfig() error {
	if config.UniqueName == "" {
		return fmt.Errorf(
			"unique_name cannot be empty (share request: %v)", config,
		)
	}

	uniqueShareName := config.UniqueName
	if !zrok_validators.IsValidBackendMode(string(config.BackendMode)) {
		return fmt.Errorf("share request [%s] has invalid backend_mode %q (valid: %v)",
			uniqueShareName, config.BackendMode,
			zrok_validators.ValidBackendModes(),
		)
	}
	if !zrok_validators.IsValidShareMode(string(config.ShareMode)) {
		return fmt.Errorf("share request [%s] has invalid share_mode %q (valid: %v)",
			uniqueShareName, config.ShareMode,
			zrok_validators.ValidShareModes(),
		)
	}
	if err := zrok_validators.ValidateTarget(config.BackendMode, config.Target); err != nil {
		return fmt.Errorf(
			"share %s has invalid target: %w",
			uniqueShareName, err,
		)
	}
	return nil
}

func (config *ManagedShareRequestConfig) PropagateShareTokenEncryptionKey(
	encryptionKey string,
) bool {
	if config.tokenEncryptionKey != "" {
		return false
	}
	if encryptionKey == "" {
		return false
	}
	config.tokenEncryptionKey = encryptionKey
	return true
}

func (config *ManagedShareRequestConfig) ApplyConditionalEncryption(
	plaintext string,
) (string, error) {
	// Encrypt plaintext if key is available, else return plaintext
	if strings.TrimSpace(config.tokenEncryptionKey) == "" {
		// if there's no token encryption key, just return the plainText
		return plaintext, nil
	}

	cipher, err := tools.NewShareTokenCipher(config.tokenEncryptionKey)
	if err != nil {
		return "", err
	}
	encryptedText, err := cipher.Encrypt(plaintext)
	if err != nil {
		return "", err
	}
	return encryptedText, nil
}

func (config *ManagedShareRequestConfig) ToShareRequest() (*sdk.ShareRequest, error) {
	if validateErr := config.ValidateConfig(); validateErr != nil {
		return nil, validateErr
	}
	shareRequest := sdk.ShareRequest{
		UniqueName:  config.UniqueName,
		BackendMode: config.BackendMode,
		ShareMode:   config.ShareMode,
		Target:      config.Target,
	}
	return &shareRequest, nil
}

type EditableConfig struct {
	Version           string                      `yaml:"version"`
	ShareRequests     []ManagedShareRequestConfig `yaml:"share_requests"`
	ChatWhitelist     []int64                     `yaml:"chat_whitelist"`
	TelegramBotSecret string                      `yaml:"telegram_bot_secret"`
	// If ShareTokenEncryptionKey is not provided, we use the TelegramBotSecret
	// to encrypt the share token instead
	ShareTokenEncryptionKey string `yaml:"share_token_encryption_key"`
	// Share token encryption is disabled by default
	// (unless ShareTokenEncryptionKey is provided explicitly)
	EnableShareTokenEncryption *bool `yaml:"enable_share_token_encryption"`
}

func (editableConfig *EditableConfig) getEffectiveEncryptionToken() string {
	var enableShareTokenEncryption bool
	if editableConfig.EnableShareTokenEncryption == nil {
		enableShareTokenEncryption = editableConfig.ShareTokenEncryptionKey != ""
	} else {
		enableShareTokenEncryption = *editableConfig.EnableShareTokenEncryption
	}

	if !enableShareTokenEncryption {
		return ""
	}
	if editableConfig.ShareTokenEncryptionKey != "" {
		return editableConfig.ShareTokenEncryptionKey
	}
	return editableConfig.TelegramBotSecret
}

func GenerateNewConfig() EditableConfig {
	return EditableConfig{
		Version:       constants.CurrentVersion,
		ShareRequests: []ManagedShareRequestConfig{},
		ChatWhitelist: []int64{},
	}
}

func (editableConfig *EditableConfig) PropagateShareTokenEncryptionKey() {
	// copy encryption key from config file into each of the share configs
	// for share configs without their own share config encryption token
	encryptionToken := editableConfig.getEffectiveEncryptionToken()

	for i := range editableConfig.ShareRequests {
		shareRequestConfig := &editableConfig.ShareRequests[i]
		propagated := shareRequestConfig.PropagateShareTokenEncryptionKey(encryptionToken)

		if propagated {
			fmt.Println(fmt.Sprintf(
				"Share No. %d [%s] encryption token propagated from main config",
				i, shareRequestConfig.UniqueName,
			))
		} else {
			fmt.Println(fmt.Sprintf(
				"Share No. %d [%s] encryption token not propagated",
				i, shareRequestConfig.UniqueName,
			))
		}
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

func LoadShareEncryptionKey() (string, error) {
	config, err := loadConfigFile()
	if err != nil {
		return "", err
	}
	if encryptionKey := strings.TrimSpace(
		config.ShareTokenEncryptionKey,
	); encryptionKey != "" {
		return encryptionKey, nil
	}
	return strings.TrimSpace(config.TelegramBotSecret), nil
}

func loadConfigFile() (EditableConfig, error) {
	configFile, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		return EditableConfig{}, fmt.Errorf("read %s: %w", constants.ConfigPath, err)
	}
	var config EditableConfig
	if err := yaml.Unmarshal(configFile, &config); err != nil {
		return EditableConfig{}, fmt.Errorf("parse %s: %w", constants.ConfigPath, err)
	}
	return config, nil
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

	var _config EditableConfig
	if err := yaml.Unmarshal(configFile, &_config); err != nil {
		log.Fatal(err)
	}
	for i, shareRequestConfig := range _config.ShareRequests {
		if validateErr := shareRequestConfig.ValidateConfig(); validateErr != nil {
			log.Println(fmt.Errorf("share request at index %d failed validation", i))
			log.Panic(validateErr)
		}
		if strings.TrimSpace(shareRequestConfig.UniqueName) == "" {
			log.Panicf(
				"share request at index %d has empty unique name: %+v",
				i, shareRequestConfig,
			)
		}
	}

	_config.PropagateShareTokenEncryptionKey()
	return _config
}
