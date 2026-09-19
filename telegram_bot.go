package main

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type CommandHandler func(msg *tgbotapi.Message) error

type TelegramBot struct {
	APIToken           string
	Debug              bool
	SharesManager      *ShareStateManager
	bot                *tgbotapi.BotAPI
	handlers           map[commandName]CommandHandler
	sendMessageChannel chan struct{}
	chatWhitelist      []int64
	isRunning          bool
}

func (b *TelegramBot) reply(chatID int64, replyTo int, text string) error {
	out := tgbotapi.NewMessage(chatID, text)
	out.ReplyToMessageID = replyTo
	_, err := b.bot.Send(out)
	return err
}

func (b *TelegramBot) handleStart(msg *tgbotapi.Message) error {
	return b.reply(
		msg.Chat.ID, msg.MessageID,
		string("Welcome! Try /"+HelpCommandName),
	)
}

func (b *TelegramBot) handleEcho(msg *tgbotapi.Message) error {
	args := msg.CommandArguments()
	if args == "" {
		return b.reply(
			msg.Chat.ID, msg.MessageID,
			string("Usage: /"+EchoCommandName+" <text>"),
		)
	}
	return b.reply(msg.Chat.ID, msg.MessageID, args)
}

func (b *TelegramBot) handleHelp(msg *tgbotapi.Message) error {
	supportedCommands := make([]string, 0, len(b.handlers))
	for handlerName := range b.handlers {
		supportedCommands = append(supportedCommands, string("/"+handlerName))
	}
	supportedCommandsStr := strings.Join(supportedCommands, ", ")
	return b.reply(
		msg.Chat.ID, msg.MessageID,
		"Supported: "+supportedCommandsStr,
	)
}

type InitTelegramBotParams struct {
	APIToken      string
	SharesManager *ShareStateManager
	Debug         bool
	ChatWhitelist []int64
}

func NewTelegramBot(initParams InitTelegramBotParams) (*TelegramBot, error) {
	apiToken := initParams.APIToken
	debug := initParams.Debug
	chatWhitelist := initParams.ChatWhitelist

	bot, err := tgbotapi.NewBotAPI(apiToken)
	if err != nil {
		return nil, err
	}

	tb := &TelegramBot{
		APIToken:           apiToken,
		Debug:              debug,
		bot:                bot,
		SharesManager:      initParams.SharesManager,
		handlers:           make(map[commandName]CommandHandler),
		sendMessageChannel: make(chan struct{}),
		chatWhitelist:      chatWhitelist,
	}
	// Register supported commands
	tb.handlers[StartCommandName] = tb.handleStart
	tb.handlers[EchoCommandName] = tb.handleEcho
	tb.handlers[HelpCommandName] = tb.handleHelp
	return tb, nil
}

func (b *TelegramBot) pollInBackground() bool {
	sharesManager := b.SharesManager

	for b.isRunning {
		for uniqueName, shareState := range sharesManager.Shares {
			shareMessages := shareState.popMessages()
			for _, shareMessage := range shareMessages {
				// broadcast messages to all whitelisted users
				message := shareMessage.String()
				b.Broadcast(fmt.Sprintf("Share '%s':\n%s", uniqueName, message))
			}
		}

		time.Sleep(1 * time.Second)
	}
	return true
}

func (b *TelegramBot) Broadcast(message string) {
	for _, userID := range b.chatWhitelist {
		log.Printf("whitelisted user: %d", userID)
		startMessage := tgbotapi.NewMessage(userID, message)
		_, sendErr := b.bot.Send(startMessage)
		if sendErr != nil {
			// TODO: use a logger instead of log.Println
			log.Println(sendErr)
		}
	}
}

func (b *TelegramBot) run() bool {
	if b.isRunning {
		return false
	}
	b.isRunning = true

	defer func() {
		b.SharesManager.Stop()
		b.isRunning = false
	}()

	b.bot.Debug = b.Debug
	log.Printf("Authorized on account %s", b.bot.Self.UserName)
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	numShares := b.SharesManager.CountShares()
	log.Printf("Currently managing %d whitelists.", len(b.chatWhitelist))
	launchMessage := fmt.Sprintf("Bot started with %d share configs.", numShares)
	b.Broadcast(launchMessage)

	go b.pollInBackground()
	updates := b.bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil {
			continue
		}

		userID := update.Message.From.ID
		if !slices.Contains(b.chatWhitelist, userID) {
			// user is not allowed to use the bot
			errReplyMessage := tgbotapi.NewMessage(
				update.Message.Chat.ID, "Unauthorized bot user.",
			)
			errReplyMessage.ReplyToMessageID = update.Message.MessageID
			_, sendErr := b.bot.Send(errReplyMessage)
			if sendErr != nil {
				// TODO: use a logger instead of log.Println
				log.Println(sendErr)
			}
			continue
		}

		log.Printf("[%s] %s", update.Message.From.UserName, update.Message.Text)
		cmd := update.Message.Command() // e.g. "start"
		// args := update.Message.CommandArguments() // e.g. "foo bar"
		commandHandler := b.handlers[commandName(cmd)]

		if commandHandler == nil {
			errReplyMessage := tgbotapi.NewMessage(
				update.Message.Chat.ID,
				string("Unknown command. Try /"+HelpCommandName),
			)
			errReplyMessage.ReplyToMessageID = update.Message.MessageID
			_, sendErr := b.bot.Send(errReplyMessage)
			if sendErr != nil {
				// TODO: use a logger instead of log.Println
				log.Println(sendErr)
			}
			continue
		}
		/*
			msg := tgbotapi.NewMessage(update.Message.Chat.ID, update.Message.Text)
			msg.ReplyToMessageID = update.Message.MessageID
			_, sendErr := b.bot.Send(msg)
			if sendErr != nil {
				// TODO: use a logger instead of log.Println
				log.Println(sendErr)
			}
		*/
		err := commandHandler(update.Message)
		if err != nil {
			log.Println(err)
		}
	}

	return false
}
