package main

import (
	"errors"
	"log"
	"os"

	"github.com/openziti/zrok/v2/sdk/golang/sdk"
	"gopkg.in/yaml.v2"
)

type ManagedShareRequestConfig struct {
	sdk.ShareRequest
	Enabled bool
}

type EditableConfig struct {
	Version           string                      `yaml:"version"`
	ShareRequests     []ManagedShareRequestConfig `yaml:"share_requests"`
	ChatWhitelist     []string                    `yaml:"chat_whitelist"`
	TelegramBotSecret string                      `yaml:"telegram_bot_secret"`
}

func GenerateNewConfig() EditableConfig {
	return EditableConfig{
		Version:       CurrentVersion,
		ShareRequests: []ManagedShareRequestConfig{},
		ChatWhitelist: []string{},
	}
}

func ConfigInit() EditableConfig {
	configFile, err := os.ReadFile(ConfigPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// config file does not exist (not initialized)
			log.Println(ConfigPath + " does not exist")
			defaultConfig := GenerateNewConfig()
			configFile, err = yaml.Marshal(defaultConfig)
			log.Printf("created default at %s", ConfigPath)
			err = os.WriteFile(ConfigPath, configFile, 0644)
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
	return config
}
