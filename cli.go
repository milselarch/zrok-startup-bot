package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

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

config flags (run, access-private, encrypt, decrypt):
  --config PATH   use PATH as the config file
  --no-config     do not load any config file

The bot (run) looks for its config file in this order:
  1. --config PATH
  2. $ZROK_STARTUP_BOT_CONFIG        (set but missing is an error)
  3. ./.config.yml                   (only when started with "go run .")
  4. /etc/zrok-startup-bot/config.yml
  5. <user config dir>/zrok-startup-bot/config.yml
  6. config.yml next to the executable

The other subcommands that read config.yml (access-private, encrypt, decrypt)
use the same order but skip step 4: they never read the system-wide
/etc/zrok-startup-bot/config.yml.

Nothing is created implicitly; if no config file is found every probed path is
listed and the command exits non-zero.

init flags:
  --dry-run   print the generated config instead of writing it
  --force     overwrite an existing config file
  --output    config file path (default: the config file found by the search,
              otherwise the per-user config directory)
  --config    alias for --output`

type CLIContext struct {
	subCommand CLISubCommandName
	stdout     io.Writer
	stderr     io.Writer
	args       []string
}

// parseSubCommandFlags is the flag parser for subcommands, which need the
// leading subcommand name stripped before the flags are parsed.
func (context CLIContext) parseSubCommandFlags(flags *flag.FlagSet) error {
	flags.Usage = func() {
		_, _ = fmt.Fprintf(context.stderr, "%s", cliUsage)
		_, _ = fmt.Fprintln(context.stdout)
	}
	args := context.args
	if len(args) > 0 && args[0] == string(context.subCommand) {
		args = args[1:]
	}
	return flags.Parse(args)
}

func SpawnFlagsSet() *flag.FlagSet {
	return flag.NewFlagSet("zrok-startup-bot", flag.ContinueOnError)
}

// flagWasSet reports whether name was given on the command line (as opposed to
// keeping its default value).
func flagWasSet(flags *flag.FlagSet, name string) bool {
	wasSet := false
	flags.Visit(func(visited *flag.Flag) {
		if visited.Name == name {
			wasSet = true
		}
	})
	return wasSet
}

// configFlags are the --config / --no-config flags shared by the subcommands
// that read config.yml. They are parsed like any other subcommand flag, so they
// have to be given before positional arguments:
//
//	zrok-startup-bot encrypt --config other.yml <SHARE_TOKEN>
type configFlags struct {
	path     *string
	noConfig *bool
}

// registerConfigFlags adds --config and --no-config to flags.
func registerConfigFlags(flags *flag.FlagSet) configFlags {
	return configFlags{
		path: flags.String(
			"config", "",
			"config file to use (default: $ZROK_STARTUP_BOT_CONFIG, then "+
				"./.config.yml under \"go run .\", "+
				"/etc/zrok-startup-bot/config.yml for run, the user config "+
				"dir, or config.yml next to the executable)",
		),
		noConfig: flags.Bool(
			"no-config", false, "do not load any config file",
		),
	}
}

func (configFlags configFlags) pathValue() string {
	if configFlags.path == nil {
		return ""
	}
	return *configFlags.path
}

func (configFlags configFlags) noConfigValue() bool {
	return configFlags.noConfig != nil && *configFlags.noConfig
}

// apply resolves the requested config file and records it for the config
// package, so every later lookup in this process uses the same file.
func (configFlags configFlags) apply(
	usage config.ConfigUsage,
) (config.ConfigLocation, error) {
	location, err := config.ResolveConfigLocation(config.ResolveOptions{
		FlagPath: configFlags.pathValue(),
		NoConfig: configFlags.noConfigValue(),
		Usage:    usage,
	})
	if err != nil {
		return config.ConfigLocation{}, err
	}
	config.SetConfigLocation(location)
	return location, nil
}

// announceConfig reports which config file was selected. It writes to stderr so
// stdout only ever carries subcommand output (tokens, keys, ...).
func announceConfig(ctx CLIContext, location config.ConfigLocation) {
	_, _ = fmt.Fprintf(ctx.stderr, "Config: %s\n", location.String())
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

	_, _ = fmt.Fprintf(cmd.Stderr, "executing:\n%q\n", cmd.Args)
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
	zrokBinary := flags.String(
		"zrok-bin", defaultZrokBinary, "zrok binary used by -access-private",
	)
	configFlags := registerConfigFlags(flags)
	if ctx.parseSubCommandFlags(flags) != nil {
		return false
	}

	// remaining args are the encrypted token plus anything destined for zrok
	positionalArgs := flags.Args()
	encryptedShareToken, argExists := tools.At(positionalArgs, 0)
	if !argExists || strings.TrimSpace(encryptedShareToken) == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr,
			"No share token / encrypted share token provided\n\n%s\n",
			cliUsage,
		)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	configLocation, configErr := configFlags.apply(config.ConfigUsageCLI)
	if configErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", configErr)
		return false
	}
	announceConfig(ctx, configLocation)

	encryptionKeyCandidates, err := config.LoadShareEncryptionKeyCandidates()
	if err != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "Failed to load share keys: %v\n", err)
		return false
	}

	remaining := positionalArgs[1:]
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
	configFlags := registerConfigFlags(flags)
	if parseErr := ctx.parseSubCommandFlags(flags); parseErr != nil {
		return false
	}

	encryptOnlyArgValue, argExists := tools.At(flags.Args(), 0)
	if !argExists || strings.TrimSpace(encryptOnlyArgValue) == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr, "Share token to encrypt not provided\n\n%s\n", cliUsage,
		)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	configLocation, configErr := configFlags.apply(config.ConfigUsageCLI)
	if configErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", configErr)
		return false
	}
	announceConfig(ctx, configLocation)

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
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
	configFlags := registerConfigFlags(flags)
	if parseErr := ctx.parseSubCommandFlags(flags); parseErr != nil {
		return false
	}

	decryptOnlyArgValue, argExists := tools.At(flags.Args(), 0)
	if !argExists || strings.TrimSpace(decryptOnlyArgValue) == "" {
		_, _ = fmt.Fprintf(
			ctx.stderr, "Encrypted share token not provided\n\n%s\n", cliUsage,
		)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	configLocation, configErr := configFlags.apply(config.ConfigUsageCLI)
	if configErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", configErr)
		return false
	}
	announceConfig(ctx, configLocation)

	tokenCipher, loadTokenCipherErr := loadTokenCipher()
	if loadTokenCipherErr != nil {
		_, _ = fmt.Fprintf(ctx.stderr, "error: %v\n", loadTokenCipherErr)
		return false
	}

	shareToken, decryptErr := tokenCipher.Decrypt(decryptOnlyArgValue)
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
// --dry-run is supplied. The default output is whatever config file the search
// path currently resolves to, so `init --force` overwrites the config that
// `run` would actually load; a fresh install writes to
// <user config dir>/zrok-startup-bot/config.yml.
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
		"output", config.DefaultInitOutputPath(),
		"path of the config file to write",
	)
	configPathFlag := flags.String(
		"config", "", "alias for --output (the config file to write)",
	)
	noConfig := flags.Bool(
		"no-config", false, "do not use any existing config file",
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
	if *noConfig {
		_, _ = fmt.Fprintf(
			ctx.stderr, "error: --no-config cannot be used with init\n",
		)
		_, _ = fmt.Fprintf(ctx.stderr, "%s\n", cliUsage)
		_, _ = fmt.Fprintln(ctx.stdout)
		return false
	}

	configFlagValue := strings.TrimSpace(*configPathFlag)
	if configFlagValue != "" {
		if flagWasSet(flags, "output") && *outputPath != configFlagValue {
			_, _ = fmt.Fprintf(
				ctx.stderr,
				"error: --config and --output disagree (%q vs %q)\n",
				configFlagValue, *outputPath,
			)
			return false
		}
		*outputPath = configFlagValue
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
