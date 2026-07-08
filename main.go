package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/openziti/zrok/v2/environment"
	"gopkg.in/yaml.v2"
)

const ConfigPath string = "config.yml"

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("lastError loading .env file")
	}
	var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	bot, err := NewTelegramBot(telegramBotSecret, true)
	if err != nil {
		log.Panic(err)
	}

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

	fmt.Println("Hello, World!")
	root, err := environment.LoadRoot()
	if err != nil {
		panic(err)
	}

	sharesManager := CreateShareStateManager(root, config)
	go bot.run()

	// Accept zrok-side TCP sessions and proxy to local SSH.
	for {
		time.Sleep(1 * time.Second)
	}
	/*
		http.HandleFunc("/", helloZrok);
		if err := http.Serve(conn, nil); err != nil {
			panic(err)
		}
	*/
}
