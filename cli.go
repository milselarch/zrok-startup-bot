package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/milselarch/zrok-startup-bot/pkg/config"
	"github.com/milselarch/zrok-startup-bot/pkg/constants"
	"github.com/milselarch/zrok-startup-bot/tools"
)

const defaultZrokBinary = "zrok2"

const cliUsage = `Usage:
  zrok-startup-bot run                                      run the telegram bot
  zrok-startup-bot init [--dry-run]                         interactively create a new config file
  zrok-startup-bot access-private <ENCRYPTED_SHARE_TOKEN>   decrypt <ENCRYPTED_SHARE_TOKEN> and run "zrok2 access private <SHARE_TOKEN>"
  zrok-startup-bot encrypt <SHARE_TOKEN>                    encrypt a share token
  zrok-startup-bot decrypt <ENCRYPTED_SHARE_TOKEN>          decrypt <ENCRYPTED_SHARE_TOKEN> and print the share token
  zrok-startup-bot gen-share-key                            generate a random share token encryption key
  zrok-startup-bot version                                  get bot version

The key is derived from telegram_bot_secret in config.yml, so blobs are only
readable on a host that can read that file.

init flags:
  --dry-run   print the generated config instead of writing it
  --force     overwrite an existing config file
  --output    config file path (default: config.yml)`

type CLIContext struct {
	subCommand CLISubCommandName
	stdout     io.Writer
	stderr     io.Writer
	args       []string
}

func (context CLIContext) parseFlags(flags *flag.FlagSet) error {
	flags.Usage = func() {
		_, _ = fmt.Fprintln(context.stderr, cliUsage)
		_, _ = fmt.Fprintln(context.stdout)
	}
	parseErr := flags.Parse(context.args)
	return parseErr
}

func SpawnFlagsSet() *flag.FlagSet {
	return flag.NewFlagSet("zrok-startup-bot", flag.ContinueOnError)
}

// parseSubCommandFlags is parseFlags for subcommands, which need the leading
// subcommand name stripped before the flags are parsed.
func (context CLIContext) parseSubCommandFlags(flags *flag.FlagSet) error {
	flags.Usage = func() {
		_, _ = fmt.Fprintln(context.stderr, cliUsage)
		_, _ = fmt.Fprintln(context.stdout)
	}
	args := context.args
	if len(args) > 0 && args[0] == string(context.subCommand) {
		args = args[1:]
	}
	return flags.Parse(args)
}

// runZrokAccessPrivate execs zrok in the foreground so its logs and access
// session are attached to this terminal.
func runZrokAccessPrivate(
	binary, shareToken string, extraArgs []string, stdout, stderr io.Writer,
) error {
	// build the full argv first; `...` is used exactly once, on the variadic
	// `arg ...string` of exec.Command
	cmdArgs := make([]string, 0, 3+len(extraArgs))
	cmdArgs = append(cmdArgs, "access", "private", shareToken)
	cmdArgs = append(cmdArgs, extraArgs...)

	cmd := exec.Command(binary, cmdArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	// redact the token (index 2 of the argv) before echoing the command
	logArgs := make([]string, len(cmd.Args))
	copy(logArgs, cmd.Args)
	if len(logArgs) > 3 {
		// TODO: add a flag to print actual share token?
		logArgs[3] = "<REDACTED_SHARE_TOKEN>"
	}

	_, _ = fmt.Fprintf(cmd.Stderr, "executing:\n%q\n", logArgs)
	return cmd.Run()
}

func loadTokenCipher() (*tools.ShareTokenCipher, error) {
	// try to get encrypted share token from -access-private
	botSecret, secretErr := config.LoadShareEncryptionKey()
	if secretErr != nil {
		return nil, secretErr
	}
	tokenCipher, cipherErr := tools.NewShareTokenCipher(botSecret)
	if cipherErr != nil {
		return nil, cipherErr
	}
	return tokenCipher, nil
}

func RunGetVersion(ctx CLIContext) {
	_, _ = fmt.Fprintf(ctx.stdout, constants.CurrentVersion)
	_, _ = fmt.Fprintf(ctx.stdout, "\n")
}

func RunAccessPrivateShare(ctx CLIContext) bool {
	flags := SpawnFlagsSet()
	accessPrivateArgValue, argExists := tools.At(ctx.args, 1)
	if !argExists {
		_, _ = fmt.Fprintf(
			ctx.stderr, "No share token / encrypted share token provided",
		)
		return false
	}

	zrokBinary := flags.String(
		"zrok-bin", defaultZrokBinary, "zrok binary used by -access-private",
	)
	if ctx.parseSubCommandFlags(flags) != nil {
		return false
	}

	encryptionKeyCandidates, err := config.LoadShareEncryptionKeyCandidates()
	if err != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "Failed to load share keys: %v\n", err)
		return false
	}

	remaining := flags.Args()[1:]
	// Anything left over (optionally after a `--` terminator) is handed to zrok:
	//   zrok-startup-bot access-private <BLOB> -- --bind 127.0.0.1:2222
	if len(remaining) > 0 && remaining[0] == "--" {
		remaining = remaining[1:]
	}

	var shareTokenPtr *string
	for _, encryptionKeyCandidate := range encryptionKeyCandidates {
		tokenCipher, loadTokenCipherErr := encryptionKeyCandidate.ToTokenCipher()
		label := encryptionKeyCandidate.GetLabel()
		_, _ = fmt.Fprintf(ctx.stdout, "Trying key: %s\n", label)

		if loadTokenCipherErr != nil {
			_, _ = fmt.Fprintf(ctx.stderr, "error trying key: %v\n", loadTokenCipherErr)
			continue
		}

		encryptedShareToken := accessPrivateArgValue
		_shareToken, decryptErr := tokenCipher.Decrypt(encryptedShareToken)
		if decryptErr != nil {
			// handle decrypt subcommand
			_, _ = fmt.Fprintf(ctx.stderr, "decryption error: %v\n", decryptErr)
			continue
		}

		shareTokenPtr = &_shareToken
		break
	}

	if shareTokenPtr == nil {
		_, _ = fmt.Fprintf(ctx.stderr, "Failed to find a key to decrypt share token\n")
		return false
	}

	shareToken := *shareTokenPtr
	if runErr := runZrokAccessPrivate(
		*zrokBinary, shareToken, remaining, ctx.stdout, ctx.stderr,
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
	// TODO: pass in a specific share whose key we want to use
	flags := SpawnFlagsSet()
	encryptOnlyArgValue, argExists := tools.At(ctx.args, 1)
	if !argExists {
		_, _ = fmt.Fprintf(
			ctx.stderr, "No share token / encrypted share token provided\n",
		)
		return false
	}

	if ctx.parseFlags(flags) != nil {
		return false
	}
	if ctx.parseSubCommandFlags(flags) != nil {
		return false
	}

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
		return false
	}
	if encryptOnlyArgValue == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr, "Share token to encrypt not provided\n",
		)
		_, _ = fmt.Fprintf(ctx.stderr, cliUsage)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	encryptedToken, err := tokenCipher.Encrypt(encryptOnlyArgValue)
	if err != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", err)
		return false
	}
	_, _ = fmt.Fprintln(ctx.stdout, encryptedToken)
	return true
}

func RunDecryptShareToken(ctx CLIContext) bool {
	// TODO: pass in a specific share whose key we want to use
	flags := SpawnFlagsSet()
	decryptOnlyArgValue, argExists := tools.At(ctx.args, 1)
	if !argExists {
		_, _ = fmt.Fprintf(
			ctx.stderr, "No encrypted share token provided",
		)
		return false
	}

	if ctx.parseFlags(flags) != nil {
		return false
	}
	if ctx.parseSubCommandFlags(flags) != nil {
		return false
	}

	if decryptOnlyArgValue == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr, "Encrypted share token not provided",
		)
		_, _ = fmt.Fprintf(ctx.stderr, cliUsage)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
		return false
	}

	encryptedShareToken := decryptOnlyArgValue
	shareToken, decryptErr := tokenCipher.Decrypt(encryptedShareToken)
	if decryptErr != nil {
		// handle decrypt subcommand
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", decryptErr)
		return false
	}
	_, _ = fmt.Fprintln(ctx.stdout, shareToken)
	return true
}

// RunGenerateShareKey generates a fresh random key for use as
// share_token_encryption_key in config.yml. The key is printed to stdout so it
// can be captured or pasted directly:
//
//	zrok-startup-bot gen-share-key
func RunGenerateShareKey(ctx CLIContext) bool {
	key, err := config.GenerateShareEncryptionKey()
	if err != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", err)
		return false
	}
	_, _ = fmt.Fprintln(ctx.stdout, key)
	return true
}

// RunInitConfig interactively creates a new config file, or prints it when
// --dry-run is supplied.
func RunInitConfig(ctx CLIContext) bool {
	flags := SpawnFlagsSet()
	dryRun := flags.Bool(
		"dry-run", false,
		"print the generated config instead of writing it",
	)
	force := flags.Bool(
		"force", false, "overwrite the config file if it already exists",
	)
	outputPath := flags.String(
		"output", constants.ConfigPath, "path of the config file to write",
	)
	if parseErr := ctx.parseSubCommandFlags(flags); parseErr != nil {
		return false
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(
			ctx.stderr, "unexpected arguments: %v\n\n%s\n",
			flags.Args(), cliUsage,
		)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	wizardErr := config.RunInitWizard(config.InitWizardOptions{
		In:         os.Stdin,
		Out:        ctx.stdout,
		DryRun:     *dryRun,
		Force:      *force,
		OutputPath: *outputPath,
	})
	if wizardErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", wizardErr)
		return false
	}
	return true
}
