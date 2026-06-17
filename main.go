package main

import (
	"fmt"
	"github.com/joho/godotenv"
	"log"
	"os"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	bot, err := NewTelegramBot(telegramBotSecret, true)
	if err != nil {
		log.Panic(err)
	}

	fmt.Println("Hello, World!")
	bot.run()
}
