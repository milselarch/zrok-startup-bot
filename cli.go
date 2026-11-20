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

	flags := flag.NewFlagSet("zrok-startup-bot", flag.ContinueOnError)
	flags.SetOutput(stderr)
	accessPrivate := flags.String(
		"access-private", "",
		"decrypt <BLOB> and run 'zrok2 access private <TOKEN>'",
	)
	decryptOnly := flags.String("decrypt", "", "decrypt <BLOB> and print the share token")
	encryptOnly := flags.String("encrypt", "", "encrypt a share token for Telegram")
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
	if *accessPrivate == "" && *decryptOnly == "" && *encryptOnly == "" {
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

	if *encryptOnly != "" {
		encryptedToken, err := tokenCipher.Encrypt(*encryptOnly)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return true, 1
		}
		fmt.Fprintln(stdout, encryptedToken)
		return true, 0
	}

	blob := *accessPrivate
	if blob == "" {
		blob = *decryptOnly
	}
	shareToken, decryptErr := tokenCipher.Decrypt(blob)
	if decryptErr != nil {
		fmt.Fprintf(stderr, "error: %v\n", decryptErr)
		return true, 1
	}

	if *accessPrivate == "" {
		fmt.Fprintln(stdout, shareToken)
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
