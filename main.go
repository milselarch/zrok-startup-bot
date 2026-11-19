package main

//go:generate go run ./tools/enumgen

import (
	"fmt"
	"log"
	"time"

	"github.com/openziti/zrok/v2/environment"
)

func main() {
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
