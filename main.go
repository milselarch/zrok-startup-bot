package main

//go:generate go run ./tools/enumgen

import (
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/milselarch/zrok-startup-bot/tools"
	"github.com/milselarch/zrok-startup-bot/zrok_validators"
	"github.com/openziti/zrok/v2/environment"
)

func runSharesManager(ctx CLIContext) bool {
	flags := SpawnFlagsSet()
	configFlags := registerConfigFlags(flags)
	if parseErr := ctx.parseSubCommandFlags(flags); parseErr != nil {
		return false
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(
			ctx.stderr, "unexpected arguments: %v\n\n%s\n",
			flags.Args(), cliUsage,
		)
		return false
	}

	configLocation, configErr := configFlags.apply(config.ConfigUsageBot)
	if configErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", configErr)
		return false
	}
	if configLocation.Disabled {
		_, _ = fmt.Fprintf(
			ctx.stderr,
			"error: --no-config cannot be used with run, the bot needs a "+
				"config file\n",
		)
		return false
	}
	log.Printf("Using config file %s", configLocation.String())

	_config, configErr := config.InitializeConfig()
	if configErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", configErr)
		return false
	}

	log.Printf("Share manager started")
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
}

// runCLI handles the non-bot entry points. handled reports whether the caller
// should exit immediately with the returned status code (i.e. CLI flags were
// supplied).
func runCLI(args []string, stdout, stderr io.Writer) (handled bool, exitCode int) {
	rawSubCommand, hasSubCommand := tools.At(args, 0)
	if !hasSubCommand {
		// no arguments supplied, just show the help usage guide
		_, _ = fmt.Fprintf(stdout, "%s", cliUsage)
		_, _ = fmt.Fprintln(stdout)
		return true, 0
	}

	if !zrok_validators.IsValidCLISubCommandName(rawSubCommand) {
		_, _ = fmt.Fprintf(stderr, "Unknown subcommand [%s]", rawSubCommand)
		_, _ = fmt.Fprintf(stderr, "%s", cliUsage)
		return false, 2
	}

	subCommand := CLISubCommandName(rawSubCommand)
	cliContext := CLIContext{
		subCommand, stdout, stderr, args,
	}

	switch subCommand {
	case RunCLISubCommandName:
		if !runSharesManager(cliContext) {
			return true, 2
		}
		return true, 0
	case InitCLISubCommandName:
		if !RunInitConfig(cliContext) {
			return true, 2
		}
		return true, 0
	case AccessPrivateCLISubCommandName:
		if !RunAccessPrivateShare(cliContext) {
			return true, 2
		}
		return true, 0
	case EncryptCLISubCommandName:
		if !RunEncryptShareToken(cliContext) {
			return true, 2
		}
		return true, 0
	case DecryptEncryptCLISubCommandName:
		if !RunDecryptShareToken(cliContext) {
			return true, 2
		}
		return true, 0
	case GenerateShareKeyCLISubCommandName:
		if !RunGenerateShareKey(cliContext) {
			return true, 2
		}
		return true, 0
	case GetVersionCLISubCommandName:
		RunGetVersion(cliContext)
		return true, 0
	default:
		_, _ = fmt.Fprintf(
			stderr, "Unknown subcommand (2) [%s]\n\n%s\n",
			rawSubCommand, cliUsage,
		)
		return true, 2
	}
}

func main() {
	// CLI helpers (decrypt / zrok2 access) exit before the bot machinery starts.
	if handled, exitCode := runCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(exitCode)
	}
	_, _ = fmt.Fprintf(os.Stderr, "Failed to execute")
	os.Exit(2)
}
