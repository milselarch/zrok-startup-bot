package main

import (
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"
)

type CommandHandler func(msg *tgbotapi.Message) error

type CommandHandle struct {
	description string
	commandName zrok_validators.CommandName
	handler     CommandHandler
}

type TelegramBot struct {
	APIToken           string
	Debug              bool
	SharesManager      *ShareStateManager
	bot                *tgbotapi.BotAPI
	handlers           map[zrok_validators.CommandName]CommandHandle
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

func (b *TelegramBot) replyTo(msg *tgbotapi.Message, text string) error {
	if msg == nil {
		log.Printf("replyTo called with nil message:\n%s", debug.Stack())
		return errors.New("SOURCE MESSAGE NOT FOUND")
	}
	return b.reply(msg.Chat.ID, msg.MessageID, text)
}

func (b *TelegramBot) handleListShares(msg *tgbotapi.Message) error {
	sharesManager := b.SharesManager
	var shareMessages []string

	sortedNames := make([]string, 0, len(sharesManager.Shares))
	for key := range sharesManager.Shares {
		sortedNames = append(sortedNames, key)
	}
	sort.Strings(sortedNames)

	for nameIdx := range sortedNames {
		uniqueShareName := sortedNames[nameIdx]
		shareState := sharesManager.Shares[uniqueShareName]
		shareMessage := shareState.GetMarkdownStateMessage()
		fmt.Printf("SHARE_MSG %d: %s\n", nameIdx, shareMessage)
		shareMessages = append(shareMessages, shareMessage)
	}
	return b.replyMarkdown(
		msg.Chat.ID, msg.MessageID,
		fmt.Sprintf(
			"Currently managing %d shares:\n\n%s",
			len(shareMessages), strings.Join(shareMessages, "\n\n"),
		),
	)
}

func (b *TelegramBot) handleChatDetails(msg *tgbotapi.Message) error {
	return b.replyTo(msg, fmt.Sprintf("Your chat ID is %d", msg.Chat.ID))
}

func (b *TelegramBot) handleStart(msg *tgbotapi.Message) error {
	shareName := msg.CommandArguments()
	if shareName == "" {
		replyMsg := string(
			"Welcome! Try /" + zrok_validators.HelpCommandName +
				" to see available commands or /" + zrok_validators.StartCommandName +
				" <YOUR_SHARE_NAME> to start a defined share",
		)
		return b.replyTo(msg, replyMsg)
	}

	shareState, err := b.SharesManager.LookupFreeShareState(shareName)
	if err != nil {
		return b.replyTo(msg, err.Error())
	}
	if shareState.shareStateStatus == zrok_validators.RunningStatus {
		return b.replyTo(msg, fmt.Sprintf(
			"Share [%s] is already running", shareName,
		))
	}
	err = shareState.Start()
	if err != nil {
		return b.replyTo(msg, fmt.Sprintf(
			"Error starting share [%s] - %s", shareName, err.Error(),
		))
	}
	return b.replyTo(msg, fmt.Sprintf(
		"Share %s started", shareName,
	))
}

func (b *TelegramBot) handleStop(msg *tgbotapi.Message) error {
	if b.SharesManager == nil {
		log.Panicf("SHARES MANAGER IS MISSING")
	}
	shareName := msg.CommandArguments()
	shareState, err := b.SharesManager.LookupFreeShareState(shareName)
	if err != nil {
		return b.replyTo(msg, err.Error())
	}
	if shareState.shareStateStatus != zrok_validators.RunningStatus {
		return b.replyTo(msg, fmt.Sprintf(
			"Share [%s] is not currently running (state is %s)",
			shareName, shareState.shareStateStatus,
		))
	}

	defer shareState.Stop()
	return b.replyTo(msg, fmt.Sprintf(
		"Stop request initiated for share [%s]",
		shareName,
	))
}

func (b *TelegramBot) handleRestart(msg *tgbotapi.Message) error {
	if b.SharesManager == nil {
		log.Panicf("SHARES MANAGER IS MISSING")
	}
	shareName := msg.CommandArguments()
	shareState, err := b.SharesManager.LookupFreeShareState(shareName)
	if err != nil {
		return b.replyTo(msg, err.Error())
	}
	if shareState.shareStateStatus != zrok_validators.RunningStatus {
		return b.replyTo(msg, fmt.Sprintf(
			"Share [%s] is not currently running (state is %s)",
			shareName, shareState.shareStateStatus,
		))
	}

	replyErr := b.replyTo(msg, fmt.Sprintf(
		"Restart request initiated for share [%s]",
		shareName,
	))
	if replyErr != nil {
		_ = fmt.Sprintf("Message reply failed: %s", replyErr.Error())
		return replyErr
	}

	err = shareState.Restart()
	if err != nil {
		return b.replyTo(msg, fmt.Sprintf(
			"Error restarting share [%s] - %s", shareName, err.Error(),
		))
	}
	return nil
}

func (b *TelegramBot) handleEcho(msg *tgbotapi.Message) error {
	args := msg.CommandArguments()
	if args == "" {
		return b.reply(
			msg.Chat.ID, msg.MessageID,
			string("Usage: /"+zrok_validators.EchoCommandName+" <text>"),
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

func (b *TelegramBot) generateCommandsHandlers() map[zrok_validators.CommandName]CommandHandle {
	handlers := make(map[zrok_validators.CommandName]CommandHandle)
	insertHandler := func(
		command zrok_validators.CommandName, handler CommandHandler,
		description string,
	) {
		if _, ok := handlers[command]; ok {
			log.Fatalf("Command handler for %s already exists", command)
		}
		handle := CommandHandle{
			commandName: command,
			description: description,
			handler:     handler,
		}
		handlers[command] = handle
	}
	insertHandler(zrok_validators.StartCommandName, b.handleStart, "start bot")
	insertHandler(zrok_validators.EchoCommandName, b.handleEcho, "echo")
	insertHandler(zrok_validators.HelpCommandName, b.handleHelp, "list out commands")
	insertHandler(zrok_validators.ListCommandName, b.handleListShares, "show all shares")
	insertHandler(zrok_validators.ChatDetailsCommandName, b.handleChatDetails, "get chat details")
	insertHandler(zrok_validators.RestartCommandName, b.handleRestart, "restart a share")
	insertHandler(zrok_validators.StopCommandName, b.handleStop, "stop a share")
	return handlers
}

func generateBotCommands(
	handlesMap map[zrok_validators.CommandName]CommandHandle,
) []tgbotapi.BotCommand {
	commands := make([]tgbotapi.BotCommand, 0, len(handlesMap))
	for _, handle := range handlesMap {
		commands = append(commands, tgbotapi.BotCommand{
			Command:     string(handle.commandName),
			Description: handle.description,
		})
	}
	return commands
}

func NewTelegramBot(initParams InitTelegramBotParams) (*TelegramBot, error) {
	apiToken := initParams.APIToken
	_debug := initParams.Debug
	chatWhitelist := initParams.ChatWhitelist

	bot, err := tgbotapi.NewBotAPI(apiToken)
	if err != nil {
		return nil, err
	}

	tb := &TelegramBot{
		APIToken:           apiToken,
		Debug:              _debug,
		bot:                bot,
		SharesManager:      initParams.SharesManager,
		handlers:           make(map[zrok_validators.CommandName]CommandHandle),
		sendMessageChannel: make(chan struct{}),
		chatWhitelist:      chatWhitelist,
	}

	tb.handlers = tb.generateCommandsHandlers()
	commands := generateBotCommands(tb.handlers)
	setCommandsConfig := tgbotapi.NewSetMyCommands(commands...)
	if _, err := bot.Request(setCommandsConfig); err != nil {
		log.Panic(err)
	}
	log.Println("Commands set successfully")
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

func (b *TelegramBot) replyMarkdown(chatID int64, replyTo int, text string) error {
	out := tgbotapi.NewMessage(chatID, text)
	out.ReplyToMessageID = replyTo
	out.ParseMode = tgbotapi.ModeMarkdownV2
	_, err := b.bot.Send(out)
	return err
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

		log.Printf(
			"[%s] %s", update.Message.From.UserName,
			update.Message.Text,
		)
		cmd := update.Message.Command() // e.g. "start"
		// args := update.Message.CommandArguments() // e.g. "foo bar"
		commandHandler := b.handlers[zrok_validators.CommandName(cmd)].handler

		if commandHandler == nil {
			errReplyMessage := tgbotapi.NewMessage(
				update.Message.Chat.ID,
				string("Unknown command. Try /"+zrok_validators.HelpCommandName),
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
