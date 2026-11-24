package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"time"

	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/milselarch/zrok-startup-bot/tools"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"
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

type CLIContext struct {
	subCommand CLISubCommandName
	stdout     io.Writer
	stderr     io.Writer
	args       []string
}

func (context CLIContext) parseFlags(flags *flag.FlagSet) error {
	flags.Usage = func() {
		_, _ = fmt.Fprintln(context.stderr, cliUsage)
	}
	parseErr := flags.Parse(context.args)
	return parseErr
}

func SpawnFlagsSet() *flag.FlagSet {
	return flag.NewFlagSet("zrok-startup-bot", flag.ContinueOnError)
}

// runZrokAccessPrivate execs zrok in the foreground so its logs and access
// session are attached to this terminal.
func runZrokAccessPrivate(binary, shareToken string, stdout, stderr io.Writer) error {
	cmd := exec.Command(binary, "access", "private", shareToken)
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

func RunSharesManager(ctx CLIContext) bool {
	// var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	_config := ConfigInit()
	flags := SpawnFlagsSet()
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(
			ctx.stderr, "unexpected arguments: %v\n\n%s\n",
			flags.Args(), cliUsage,
		)
		return false
	}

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
	sharesManager := CreateShareStateManager(zrokRoot, _config)
	botParams := InitTelegramBotParams{
		APIToken:      _config.TelegramBotSecret,
		SharesManager: sharesManager,
		Debug:         true,
		ChatWhitelist: _config.ChatWhitelist,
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
	return true
}

func loadTokenCipher() (*tools.ShareTokenCipher, error) {
	// try to get encrypted share token from -access-private
	botSecret, secretErr := config.LoadTelegramBotSecret()
	if secretErr != nil {
		return nil, secretErr
	}
	tokenCipher, cipherErr := tools.NewShareTokenCipher(botSecret)
	if cipherErr != nil {
		return nil, secretErr
	}
	return tokenCipher, nil
}

func RunAccessPrivateShare(ctx CLIContext) bool {
	flags := SpawnFlagsSet()
	accessPrivateArgValue := flags.String(
		"access-private", "",
		"decrypt <ENCRYPTED_SHARE_TOKEN> and run 'zrok2 access private <TOKEN>'",
	)
	zrokBinary := flags.String(
		"zrok-bin", defaultZrokBinary, "zrok binary used by -access-private",
	)
	if ctx.parseFlags(flags) != nil {
		return false
	}

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
		return false
	}

	// try to get encrypted share token from -access-private
	encryptedShareToken := *accessPrivateArgValue
	shareToken, decryptErr := tokenCipher.Decrypt(encryptedShareToken)
	if decryptErr != nil {
		// handle decrypt subcommand
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", decryptErr)
		return false
	}

	if runErr := runZrokAccessPrivate(
		*zrokBinary, shareToken, ctx.stdout, ctx.stderr,
	); runErr != nil {
		_, _ = fmt.Fprintf(
			ctx.stderr, "error running %s access private: %v\n",
			*zrokBinary, runErr,
		)
		return false
	}
	return true
}

func RunEncryptShareToken(ctx CLIContext) bool {
	flags := SpawnFlagsSet()
	encryptOnlyArgValue := flags.String(
		"encrypt", "",
		"encrypt a share token for Telegram to get <ENCRYPTED_SHARE_TOKEN>",
	)

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
		return false
	}
	if *encryptOnlyArgValue == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr, "Share token to encrypt not provided",
		)
		_, _ = fmt.Fprintf(ctx.stderr, cliUsage)
		return false
	}

	encryptedToken, err := tokenCipher.Encrypt(*encryptOnlyArgValue)
	if err != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", err)
		return true
	}
	_, _ = fmt.Fprintln(ctx.stdout, encryptedToken)
	return true
}

func RunDecryptShareToken(ctx CLIContext) bool {
	flags := SpawnFlagsSet()
	decryptOnlyArgValue := flags.String(
		"decrypt", "",
		"decrypt <ENCRYPTED_SHARE_TOKEN> and print the share token",
	)
	if *decryptOnlyArgValue == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr, "encrypted share token not provided",
		)
		_, _ = fmt.Fprintf(ctx.stderr, cliUsage)
		return false
	}

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
		return false
	}

	encryptedShareToken := *decryptOnlyArgValue
	shareToken, decryptErr := tokenCipher.Decrypt(encryptedShareToken)
	if decryptErr != nil {
		// handle decrypt subcommand
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", decryptErr)
		return false
	}
	_, _ = fmt.Fprintln(ctx.stdout, shareToken)
	return true
}

// RunCLI handles the non-bot entry points. handled reports whether the caller
// should exit immediately with the returned status code (i.e. CLI flags were
// supplied).
func RunCLI(args []string, stdout, stderr io.Writer) (handled bool, exitCode int) {
	rawSubCommand, hasSubCommand := tools.At(args, 0)
	if !hasSubCommand {
		// no arguments supplied, just show the help usage guide
		_, _ = fmt.Fprintf(stdout, cliUsage)
		return true, 0
	}

	if !zrok_validators.IsValidCLISubCommandName(rawSubCommand) {
		_, _ = fmt.Fprintf(stderr, "Unknown subcommand [%s]", rawSubCommand)
		_, _ = fmt.Fprintf(stderr, cliUsage)
		return false, 2
	}

	subCommand := CLISubCommandName(rawSubCommand)
	cliContext := CLIContext{
		subCommand, stdout, stderr, args,
	}

	switch subCommand {
	case RunCLISubCommandName:
		RunSharesManager(cliContext)
		return true, 0
	case AccessPrivateCLISubCommandName:
		RunAccessPrivateShare(cliContext)
		return true, 0
	case EncryptCLISubCommandName:
		RunEncryptShareToken(cliContext)
		return true, 0
	case DecryptEncryptCLISubCommandName:
		RunDecryptShareToken(cliContext)
		return true, 0
	default:
		_, _ = fmt.Fprintf(stderr, "Unknown subcommand (2) [%s]", rawSubCommand)
		_, _ = fmt.Fprintf(stderr, cliUsage)
		return false, 2
	}
}
