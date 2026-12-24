package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
	"gopkg.in/yaml.v2"
)

// InitWizardOptions controls the interactive creation of a new config file.
type InitWizardOptions struct {
	// In is the prompt input, os.Stdin when nil.
	In io.Reader
	// Out receives the prompts and the generated YAML (dry run).
	Out io.Writer
	// DryRun prints the generated config instead of writing it to disk.
	DryRun bool
	// Force allows overwriting an existing config file.
	Force bool
	// OutputPath is the file to write; a default path is only applied when it
	// is empty (see config.DefaultInitOutputPath).
	OutputPath string
}

// RunInitWizard interactively builds a new config from prompts and either
// writes it to disk or, when DryRun is set, prints it out.
func RunInitWizard(options InitWizardOptions) error {
	if options.Out == nil {
		options.Out = io.Discard
	}
	if options.In == nil {
		options.In = os.Stdin
	}

	outputPath := strings.TrimSpace(options.OutputPath)
	if outputPath == "" {
		outputPath = constants.ConfigPath
	}
	if !options.DryRun && !options.Force {
		if _, statErr := os.Stat(outputPath); statErr == nil {
			return fmt.Errorf(
				"%s already exists (re-run with --force to overwrite it)",
				outputPath,
			)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
	}

	reader := bufio.NewReader(options.In)
	_, _ = fmt.Fprintln(options.Out, "Creating a new config.")
	_, _ = fmt.Fprintln(options.Out, "Press enter to skip optional fields.")
	_, _ = fmt.Fprintln(options.Out, "")

	botSecret, secretErr := promptRequired(
		reader, options.Out, "telegram_bot_secret",
		" (required, obtained from @BotFather): ",
	)
	if secretErr != nil {
		return secretErr
	}

	chatWhitelist, whitelistErr := promptChatWhitelist(reader, options.Out)
	if whitelistErr != nil {
		return whitelistErr
	}

	newConfig := EditableConfig{
		Version:           constants.CurrentVersion,
		ShareRequests:     []ManagedShareRequestConfig{},
		ChatWhitelist:     chatWhitelist,
		TelegramBotSecret: botSecret,
	}
	configYAML, marshalErr := yaml.Marshal(newConfig)
	if marshalErr != nil {
		return marshalErr
	}

	if options.DryRun {
		_, _ = fmt.Fprintf(options.Out, "\n# %s (dry run, not written)\n", outputPath)
		_, writeErr := options.Out.Write(configYAML)
		return writeErr
	}

	// the default location is a per-user config directory, so create it first
	if outputDir := filepath.Dir(outputPath); outputDir != "" && outputDir != "." {
		if mkdirErr := os.MkdirAll(outputDir, 0700); mkdirErr != nil {
			return mkdirErr
		}
	}

	// the file holds the bot secret, so keep it owner-readable only
	if writeErr := os.WriteFile(outputPath, configYAML, 0600); writeErr != nil {
		return writeErr
	}
	_, _ = fmt.Fprintf(options.Out, "\nwrote %s\n", outputPath)
	return nil
}

// promptLine writes question and reads a single trimmed line. A trailing line
// without a newline (EOF) is still accepted; io.EOF is returned only when there
// is nothing left to read.
func promptLine(reader *bufio.Reader, out io.Writer, question string) (string, error) {
	if _, err := fmt.Fprint(out, question); err != nil {
		return "", err
	}
	line, readErr := reader.ReadString('\n')
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return "", readErr
	}
	answer := strings.TrimSpace(line)
	if errors.Is(readErr, io.EOF) && answer == "" {
		return "", io.EOF
	}
	return answer, nil
}

// promptRequired keeps asking until a non-empty answer is given.
func promptRequired(
	reader *bufio.Reader, out io.Writer, label, hint string,
) (string, error) {
	for {
		answer, err := promptLine(reader, out, label+hint)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", fmt.Errorf("%s is required", label)
			}
			return "", err
		}
		if answer != "" {
			return answer, nil
		}
		_, _ = fmt.Fprintf(out, "  %s is required\n", label)
	}
}

// promptChatWhitelist collects optional, comma separated chat ids.
func promptChatWhitelist(reader *bufio.Reader, out io.Writer) ([]int64, error) {
	for {
		answer, err := promptLine(
			reader, out,
			"chat_whitelist (comma separated chat ids, empty for none): ",
		)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return []int64{}, nil
			}
			return nil, err
		}
		if answer == "" {
			return []int64{}, nil
		}
		chatIDs, parseErr := parseChatWhitelist(answer)
		if parseErr != nil {
			_, _ = fmt.Fprintf(out, "  %v\n", parseErr)
			continue
		}
		return chatIDs, nil
	}
}

func parseChatWhitelist(rawValue string) ([]int64, error) {
	var chatIDs []int64
	for _, rawChatID := range strings.Split(rawValue, ",") {
		rawChatID = strings.TrimSpace(rawChatID)
		if rawChatID == "" {
			continue
		}
		chatID, parseErr := strconv.ParseInt(rawChatID, 10, 64)
		if parseErr != nil {
			return nil, fmt.Errorf("%q is not a valid chat id", rawChatID)
		}
		chatIDs = append(chatIDs, chatID)
	}
	if len(chatIDs) == 0 {
		return []int64{}, nil
	}
	return chatIDs, nil
}
