package main

//go:generate go run ./tools/enumgen

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/openziti/zrok/v2/environment"
)

const defaultZrokBinary = "zrok2"

const cliUsage = `Usage:
  zrok-startup-bot run                                      run the telegram bot
  zrok-startup-bot -access-private <ENCRYPTED_SHARE_TOKEN>	decrypt <BLOB> and run "zrok2 access private <TOKEN>"
  zrok-startup-bot -encrypt <ENCRYPTED_SHARE_TOKEN>         encrypt a share token for pasting into Telegram
  zrok-startup-bot -decrypt <BLOB>              			decrypt <BLOB> and print the share token

The key is derived from telegram_bot_secret in config.yml, so blobs are only
readable on a host that can read that file.`

func main() {
	// CLI helpers (decrypt / zrok2 access) exit before the bot machinery starts.
	if handled, exitCode := RunCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(exitCode)
	}

	// var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	config := ConfigInit()
	fmt.Println("Hello, World!")
	// load zrok root config info
	zrokRoot, err := environment.LoadRoot()
	if err != nil {
		log.Printf("Failed to load root environment")
		panic(err)
	}
	if !zrokRoot.IsEnabled() {
		log.Fatal("zrok environment is not enabled;")
	}

	deleteSharesErr := DeleteAllShares(zrokRoot)
	if deleteSharesErr != nil {
		log.Fatal(deleteSharesErr)
	}

	log.Println("All pre-existing shares deleted")
	sharesManager := CreateShareStateManager(zrokRoot, config)
	botParams := InitTelegramBotParams{
		APIToken:      config.TelegramBotSecret,
		SharesManager: sharesManager,
		Debug:         true,
		ChatWhitelist: config.ChatWhitelist,
	}
	bot, err := NewTelegramBot(botParams)
	if err != nil {
		log.Printf("Failed to start Telegram bot")
		log.Panic(err)
	}

	// sharesManager := CreateShareStateManager(root, config)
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
