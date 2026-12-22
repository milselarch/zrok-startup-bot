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
	TokenEncryptionKey string          `yaml:"token_encryption_key"`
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
	if config.TokenEncryptionKey != "" {
		return false
	}
	if encryptionKey == "" {
		return false
	}
	config.TokenEncryptionKey = encryptionKey
	return true
}

func (config *ManagedShareRequestConfig) ApplyConditionalEncryption(
	plaintext string,
) (string, error) {
	// Encrypt plaintext if key is available, else return plaintext
	if strings.TrimSpace(config.TokenEncryptionKey) == "" {
		// if there's no token encryption key, just return the plainText
		return plaintext, nil
	}

	cipher, err := tools.NewShareTokenCipher(config.TokenEncryptionKey)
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
	location, err := ActiveConfigLocation()
	if err != nil {
		return "", err
	}
	if location.Disabled {
		return "", ErrConfigDisabled
	}
	configFile, readErr := os.ReadFile(location.Path)
	if readErr != nil {
		return "", fmt.Errorf(
			"read %s (%s): %w", location.Path, location.Describe(), readErr,
		)
	}
	var config EditableConfig
	if err := yaml.Unmarshal(configFile, &config); err != nil {
		return "", fmt.Errorf(
			"parse %s (%s): %w", location.Path, location.Describe(), err,
		)
	}
	return strings.TrimSpace(config.TelegramBotSecret), nil
}

func LoadShareEncryptionKey() (string, error) {
	loadedConfig, err := loadConfigFile()
	if err != nil {
		return "", err
	}
	// returns "" when encryption is disabled, which is what the bot does
	return loadedConfig.getEffectiveEncryptionToken(), nil
}

type EncryptionKeyCandidate struct {
	label string
	key   string
}

func (candidate EncryptionKeyCandidate) ToTokenCipher() (*tools.ShareTokenCipher, error) {
	tokenCipher, cipherErr := tools.NewShareTokenCipher(candidate.key)
	if cipherErr != nil {
		return nil, cipherErr
	}
	return tokenCipher, nil
}
func (candidate EncryptionKeyCandidate) GetKey() string {
	return candidate.key
}
func (candidate EncryptionKeyCandidate) GetLabel() string {
	return candidate.label
}

// LoadShareEncryptionKeyCandidates returns every key a blob from this config
// could have been encrypted with, in priority order and deduplicated:
//  1. whatever the bot would use right now
//  2. telegram_bot_secret
//  3. per-share token_encryption_key overrides
//
// Explicit keys are included even when encryption is currently disabled:
// flipping enable_share_token_encryption to false does not invalidate blobs
// that already went out over Telegram.
func LoadShareEncryptionKeyCandidates() ([]EncryptionKeyCandidate, error) {
	loadedConfig, err := loadConfigFile()
	if err != nil {
		return nil, err
	}

	keys := make([]EncryptionKeyCandidate, 0, 2+len(loadedConfig.ShareRequests))
	seen := make(map[string]struct{}, cap(keys))
	addCandidate := func(candidate EncryptionKeyCandidate) {
		key := strings.TrimSpace(candidate.GetKey())
		if key == "" {
			return
		}
		if _, duplicate := seen[key]; duplicate {
			return
		}
		seen[key] = struct{}{}
		keys = append(keys, candidate)
	}

	effectiveTokenCandidate := EncryptionKeyCandidate{
		key:   loadedConfig.getEffectiveEncryptionToken(),
		label: "Effective Encryption Token",
	}
	addCandidate(effectiveTokenCandidate)

	telegramBotTokenCandidate := EncryptionKeyCandidate{
		key:   loadedConfig.TelegramBotSecret,
		label: "Telegram Bot Token",
	}
	addCandidate(telegramBotTokenCandidate)

	for i := range loadedConfig.ShareRequests {
		shareRequest := loadedConfig.ShareRequests[i]
		uniqueName := shareRequest.UniqueName
		label := fmt.Sprintf("Key for share no. %d [%s]", i, uniqueName)
		shareCandidate := EncryptionKeyCandidate{
			key:   shareRequest.TokenEncryptionKey,
			label: label,
		}
		addCandidate(shareCandidate)
	}
	return keys, nil
}

func loadConfigFile() (EditableConfig, error) {
	loadedConfig, _, err := LoadConfigFileWithLocation()
	return loadedConfig, err
}

// LoadConfigFileWithLocation parses the config file found by the config file
// search, also reporting where it came from.
func LoadConfigFileWithLocation() (EditableConfig, ConfigLocation, error) {
	location, err := ActiveConfigLocation()
	if err != nil {
		return EditableConfig{}, ConfigLocation{}, err
	}
	if location.Disabled {
		return EditableConfig{}, location, ErrConfigDisabled
	}
	configFile, readErr := os.ReadFile(location.Path)
	if readErr != nil {
		return EditableConfig{}, location, fmt.Errorf(
			"read %s (%s): %w", location.Path, location.Describe(), readErr,
		)
	}
	var config EditableConfig
	if err := yaml.Unmarshal(configFile, &config); err != nil {
		return EditableConfig{}, location, fmt.Errorf(
			"parse %s (%s): %w", location.Path, location.Describe(), err,
		)
	}
	return config, location, nil
}

// InitializeConfig loads the config file used by the bot. When no config file
// was found anywhere in the search path, an empty one is created at the
// fallback location (./config.yml) as before. Explicitly requested config files
// (--config / $APP_CONFIG) are never created silently.
func InitializeConfig() (EditableConfig, error) {
	location, err := ActiveConfigLocation()
	if err != nil {
		return EditableConfig{}, err
	}
	if location.Disabled {
		return EditableConfig{}, ErrConfigDisabled
	}

	configFile, readErr := os.ReadFile(location.Path)
	if readErr != nil {
		if !errors.Is(readErr, os.ErrNotExist) {
			// some other read error (permissions, I/O, etc.)
			return EditableConfig{}, fmt.Errorf(
				"read %s (%s): %w", location.Path, location.Describe(), readErr,
			)
		}
		if !location.Fallback {
			return EditableConfig{}, fmt.Errorf(
				"%s (%s) does not exist; create it with "+
					"`zrok-startup-bot init --output %s`",
				location.Path, location.Describe(), location.Path,
			)
		}
		// not initialized yet: write an empty config so there is a file to edit
		log.Printf("%s does not exist", location.Path)
		defaultConfig := GenerateNewConfig()
		configFile, err = yaml.Marshal(defaultConfig)
		if err != nil {
			return EditableConfig{}, err
		}
		if writeErr := os.WriteFile(location.Path, configFile, 0644); writeErr != nil {
			return EditableConfig{}, writeErr
		}
		log.Printf("created default at %s", location.Path)
	}

	var _config EditableConfig
	if err := yaml.Unmarshal(configFile, &_config); err != nil {
		return EditableConfig{}, fmt.Errorf(
			"parse %s (%s): %w", location.Path, location.Describe(), err,
		)
	}
	for i, shareRequestConfig := range _config.ShareRequests {
		if validateErr := shareRequestConfig.ValidateConfig(); validateErr != nil {
			return EditableConfig{}, fmt.Errorf(
				"share request at index %d failed validation: %w", i, validateErr,
			)
		}
		if strings.TrimSpace(shareRequestConfig.UniqueName) == "" {
			return EditableConfig{}, fmt.Errorf(
				"share request at index %d has empty unique name: %+v",
				i, shareRequestConfig,
			)
		}
	}

	_config.PropagateShareTokenEncryptionKey()
	return _config, nil
}
