package main

import (
	"log"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type CommandHandler func(msg *tgbotapi.Message) error

type TelegramBot struct {
	APIToken string
	Debug    bool
	bot      *tgbotapi.BotAPI
	handlers map[string]CommandHandler
}

func (b *TelegramBot) handleStart(msg *tgbotapi.Message, args string) error {
	return b.reply(msg.Chat.ID, msg.MessageID, "Welcome! Try /help")
}

func (b *TelegramBot) handleEcho(msg *tgbotapi.Message, args string) error {
	if args == "" {
		return b.reply(msg.Chat.ID, msg.MessageID, "Usage: /echo <text>")
	}
	return b.reply(msg.Chat.ID, msg.MessageID, args)
}

func (b *TelegramBot) handleHelp(msg *tgbotapi.Message, args string) error {
	return b.reply(msg.Chat.ID, msg.MessageID, "Supported: /start, /echo, /help")
}

func (b *TelegramBot) reply(chatID int64, replyTo int, text string) error {
	out := tgbotapi.NewMessage(chatID, text)
	out.ReplyToMessageID = replyTo
	_, err := b.bot.Send(out)
	return err
}

func NewTelegramBot(apiToken string, debug bool) (*TelegramBot, error) {
	bot, err := tgbotapi.NewBotAPI(apiToken)
	if err != nil {
		return nil, err
	}

	tb := &TelegramBot{
		APIToken: apiToken,
		Debug:    debug,
		bot:      bot,
		handlers: make(map[string]CommandHandler),
	}
	// Register supported commands
	tb.handlers["start"] = tb.handleStart
	tb.handlers["echo"] = tb.handleEcho
	tb.handlers["help"] = tb.handleHelp
	return tb, nil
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
			cmd := update.Message.Command()           // e.g. "start"
			args := update.Message.CommandArguments() // e.g. "foo bar"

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
