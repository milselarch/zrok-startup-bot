package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/milselarch/zrok-startup-bot/tools"
)

// RunCLI handles the non-bot entry points. handled reports whether the caller
// should exit immediately with the returned status code (i.e. CLI flags were
// supplied).
func RunCLI(args []string, stdout, stderr io.Writer) (handled bool, exitCode int) {
	if len(args) == 0 {
		return false, 0
	}

	// "run" is the only path that starts the bot: hand control back to main.
	if args[0] == "run" {
		if len(args) > 1 {
			_, _ = fmt.Fprintf(
				stderr, "unexpected arguments after \"run\": %v\n\n%s\n", args[1:], cliUsage,
			)
			return true, 2
		}
		return false, 0
	}

	flags := flag.NewFlagSet("zrok-startup-bot", flag.ContinueOnError)
	flags.SetOutput(stderr)
	accessPrivateArgValue := flags.String(
		"access-private", "",
		"decrypt <ENCRYPTED_SHARE_TOKEN> and run 'zrok2 access private <TOKEN>'",
	)
	decryptOnlyArgValue := flags.String(
		"decrypt", "",
		"decrypt <ENCRYPTED_SHARE_TOKEN> and print the share token",
	)
	encryptOnlyArgValue := flags.String("encrypt", "", "encrypt a share token for Telegram")
	zrokBinary := flags.String(
		"zrok-bin", defaultZrokBinary, "zrok binary used by -access-private",
	)
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, cliUsage)
	}

	if parseErr := flags.Parse(args); parseErr != nil {
		if errors.Is(parseErr, flag.ErrHelp) {
			return true, 0
		}
		return true, 2
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "unexpected arguments: %v\n\n%s\n", flags.Args(), cliUsage)
		return true, 2
	}
	if *accessPrivateArgValue == "" && *decryptOnlyArgValue == "" && *encryptOnlyArgValue == "" {
		_, _ = fmt.Fprintln(stderr, cliUsage)
		return true, 2
	}

	botSecret, secretErr := config.LoadTelegramBotSecret()
	if secretErr != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", secretErr)
		return true, 1
	}
	tokenCipher, cipherErr := tools.NewShareTokenCipher(botSecret)
	if cipherErr != nil {
		fmt.Fprintf(stderr, "error: %v\n", cipherErr)
		return true, 1
	}

	if *encryptOnlyArgValue != "" {
		// handle encrypt subcommand
		encryptedToken, err := tokenCipher.Encrypt(*encryptOnlyArgValue)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return true, 1
		}
		fmt.Fprintln(stdout, encryptedToken)
		return true, 0
	}

	if *decryptOnlyArgValue != "" {
		// handle decrypt subcommand

		encryptedShareToken := *decryptOnlyArgValue
		shareToken, decryptErr := tokenCipher.Decrypt(encryptedShareToken)
		if decryptErr != nil {
			// handle decrypt subcommand
			fmt.Fprintf(stderr, "error: %v\n", decryptErr)
			return true, 1
		}
		fmt.Fprintln(stdout, shareToken)
	}

	// try to get encrypted share token from -access-private
	encryptedShareToken := *accessPrivateArgValue
	shareToken, decryptErr := tokenCipher.Decrypt(encryptedShareToken)
	if decryptErr != nil {
		// handle decrypt subcommand
		fmt.Fprintf(stderr, "error: %v\n", decryptErr)
		return true, 1
	}

	if *accessPrivateArgValue == "" {
		fmt.Errorf("no encrypted share token provided")
		return true, 0
	}
	if runErr := runZrokAccessPrivate(*zrokBinary, shareToken, stdout, stderr); runErr != nil {
		fmt.Fprintf(stderr, "error running %s access private: %v\n", *zrokBinary, runErr)
		return true, 1
	}
	return true, 0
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
