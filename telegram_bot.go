package main

import (
	"log"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type TelegramBot struct {
	APIToken string
	Debug    bool
	bot      *tgbotapi.BotAPI
}

func NewTelegramBot(apiToken string, debug bool) (*TelegramBot, error) {
	bot, err := tgbotapi.NewBotAPI(apiToken)
	if err != nil {
		return nil, err
	}
	return &TelegramBot{
		APIToken: apiToken,
		Debug:    debug,
		bot:      bot,
	}, nil
}

func (b *TelegramBot) run() {
	b.bot.Debug = b.Debug
	log.Printf("Authorized on account %s", b.bot.Self.UserName)
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := b.bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message != nil { // If we got a message
			log.Printf("[%s] %s", update.Message.From.UserName, update.Message.Text)

			msg := tgbotapi.NewMessage(update.Message.Chat.ID, update.Message.Text)
			msg.ReplyToMessageID = update.Message.MessageID
			_, sendErr := b.bot.Send(msg)
			if sendErr != nil {
				// TODO: use a logger instead of log.Println
				log.Println(sendErr)
			}
		}
	}
}
