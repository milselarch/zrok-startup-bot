package main

import (
	"fmt"
	"log"
	"time"

	"github.com/joho/godotenv"
	"github.com/openziti/zrok/v2/environment"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("lastError loading .env file")
	}

	// var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	config := ConfigInit()
	var telegramBotSecret = config.TelegramBotSecret
	bot, err := NewTelegramBot(telegramBotSecret, true)
	if err != nil {
		log.Printf("Failed to start Telegram bot")
		log.Panic(err)
	}

	fmt.Println("Hello, World!")
	root, err := environment.LoadRoot()
	if err != nil {
		log.Printf("Failed to load root environment")
		panic(err)
	}

	// sharesManager := CreateShareStateManager(root, config)
	CreateShareStateManager(root, config)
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
