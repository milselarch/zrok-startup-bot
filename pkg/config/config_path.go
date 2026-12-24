package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
)

// ErrConfigDisabled is returned by the config loaders when config loading was
// explicitly turned off with --no-config.
var ErrConfigDisabled = errors.New(
	"config loading is disabled (--no-config was supplied)",
)

// ConfigUsage says which entry point is asking for the config file, because the
// bot and the helper subcommands search a different set of locations.
type ConfigUsage int

const (
	// ConfigUsageCLI is used by the subcommands that need the config (or just
	// the encryption key) but are not the bot itself.
	ConfigUsageCLI ConfigUsage = iota
	// ConfigUsageBot is used by `run`, which additionally honours the
	// system-wide /etc/zrok-startup-bot/config.yml.
	ConfigUsageBot
)

func (usage ConfigUsage) String() string {
	switch usage {
	case ConfigUsageBot:
		return "run"
	case ConfigUsageCLI:
		return "cli"
	default:
		return fmt.Sprintf("unknown usage (%d)", int(usage))
	}
}

// ConfigSource identifies where the config file path came from, so logs and
// error messages can explain why a particular file was picked.
type ConfigSource int

const (
	// ConfigSourceFlag means the path came from --config PATH.
	ConfigSourceFlag ConfigSource = iota
	// ConfigSourceEnv means the path came from $ZROK_STARTUP_BOT_CONFIG.
	ConfigSourceEnv
	// ConfigSourceGoRunWorkingDir means ./.config.yml was used by a `go run` build.
	ConfigSourceGoRunWorkingDir
	// ConfigSourceSystem means /etc/zrok-startup-bot/config.yml was used.
	ConfigSourceSystem
	// ConfigSourceUserConfigDir means os.UserConfigDir() was used.
	ConfigSourceUserConfigDir
	// ConfigSourceExecutable means config.yml next to the binary was used.
	ConfigSourceExecutable
	// ConfigSourceNone means --no-config was supplied.
	ConfigSourceNone
)

func (source ConfigSource) String() string {
	switch source {
	case ConfigSourceFlag:
		return "--config"
	case ConfigSourceEnv:
		return "$" + constants.ConfigPathEnvVar
	case ConfigSourceGoRunWorkingDir:
		return "./" + constants.GoRunConfigPath + " (go run)"
	case ConfigSourceSystem:
		return constants.SystemConfigDir
	case ConfigSourceUserConfigDir:
		return "user config dir (" + constants.AppConfigDirName + ")"
	case ConfigSourceExecutable:
		return "next to the executable"
	case ConfigSourceNone:
		return "--no-config"
	default:
		return fmt.Sprintf("unknown source (%d)", int(source))
	}
}

// ConfigLocation is the resolved config file path.
type ConfigLocation struct {
	// Path is the config file to read, absolute where possible.
	Path string
	// Source records which precedence rule produced Path.
	Source ConfigSource
	// Disabled is set when --no-config was supplied.
	Disabled bool
	// Explicit marks paths named by the user (--config / $ZROK_STARTUP_BOT_CONFIG)
	// as opposed to discovered ones.
	Explicit bool
	// Usage records which entry point resolved this location.
	Usage ConfigUsage
}

// Describe explains why this path was selected, for logs and error messages.
func (location ConfigLocation) Describe() string {
	if location.Disabled {
		return "disabled with --no-config"
	}
	return "from " + location.Source.String()
}

func (location ConfigLocation) String() string {
	if location.Disabled {
		return "no config file (--no-config)"
	}
	return fmt.Sprintf("%s (%s)", location.Path, location.Describe())
}

// ConfigNotFoundError reports that the config file search came up empty,
// naming every path that was probed.
type ConfigNotFoundError struct {
	Usage       ConfigUsage
	ProbedPaths []string
}

func (err *ConfigNotFoundError) Error() string {
	var message strings.Builder
	if err.Usage == ConfigUsageBot {
		message.WriteString("no config file found for `run`, probed:")
	} else {
		message.WriteString("no config file found, probed:")
	}
	for _, probedPath := range err.ProbedPaths {
		message.WriteString("\n  " + probedPath)
	}
	message.WriteString(
		"\ncreate one with `zrok-startup-bot init`, " +
			"or point at one with --config PATH",
	)
	return message.String()
}

// IsGoRun reports whether this executable was built and launched by `go run`,
// which compiles into <TMPDIR>/go-build<digits>/b<nnn>/exe/<binary>. Only in that
// case is ./.config.yml part of the config file search: a binary produced by
// `go build` (or installed from a module version) never picks up a stray
// ./.config.yml from the directory it happens to be started in.
func IsGoRun() bool {
	executablePath, err := os.Executable()
	if err != nil {
		return false
	}
	// both paths are compared after resolving symlinks (macOS puts TMPDIR
	// behind /private/var)
	executablePath, err = filepath.EvalSymlinks(executablePath)
	if err != nil {
		return false
	}
	tempDir := os.TempDir()
	tempDir, err = filepath.EvalSymlinks(tempDir)
	if err != nil {
		return false
	}
	relativePath, err := filepath.Rel(tempDir, executablePath)
	if err != nil {
		return false
	}
	// <TMPDIR>/go-build<digits>/b<nnn>/exe/<binary>
	pathParts := strings.Split(relativePath, string(filepath.Separator))
	if len(pathParts) != 4 {
		return false
	}
	return strings.HasPrefix(pathParts[0], "go-build") &&
		strings.HasPrefix(pathParts[1], "b") &&
		pathParts[2] == "exe"
}

// ResolveOptions controls ResolveConfigLocation. The zero value performs the
// real lookup for a helper subcommand; the hooks exist so the precedence rules
// can be tested.
type ResolveOptions struct {
	// FlagPath is the value of --config, when supplied.
	FlagPath string
	// NoConfig is set when --no-config was supplied.
	NoConfig bool
	// Usage selects the location set: ConfigUsageBot also probes /etc.
	Usage ConfigUsage

	// CWD overrides os.Getwd.
	CWD string
	// LookupEnv overrides os.LookupEnv.
	LookupEnv func(key string) (string, bool)
	// UserConfigDir overrides os.UserConfigDir.
	UserConfigDir func() (string, error)
	// Executable overrides os.Executable.
	Executable func() (string, error)
	// Stat overrides os.Stat.
	Stat func(path string) (os.FileInfo, error)
	// GoRun overrides IsGoRun.
	GoRun func() bool
}

func (options ResolveOptions) lookupEnv(key string) (string, bool) {
	if options.LookupEnv != nil {
		return options.LookupEnv(key)
	}
	return os.LookupEnv(key)
}

func (options ResolveOptions) userConfigDir() (string, error) {
	if options.UserConfigDir != nil {
		return options.UserConfigDir()
	}
	return os.UserConfigDir()
}

func (options ResolveOptions) executable() (string, error) {
	if options.Executable != nil {
		return options.Executable()
	}
	return os.Executable()
}

func (options ResolveOptions) stat(path string) (os.FileInfo, error) {
	if options.Stat != nil {
		return options.Stat(path)
	}
	return os.Stat(path)
}

func (options ResolveOptions) goRun() bool {
	if options.GoRun != nil {
		return options.GoRun()
	}
	return IsGoRun()
}

func (options ResolveOptions) cwd() (string, error) {
	if strings.TrimSpace(options.CWD) != "" {
		return filepath.Abs(options.CWD)
	}
	return os.Getwd()
}

// configFileExists reports whether path holds a config file. A directory named
// config.yml is not a config file.
func (options ResolveOptions) configFileExists(path string) bool {
	fileInfo, err := options.stat(path)
	if err != nil {
		return false
	}
	return !fileInfo.IsDir()
}

// ResolveConfigLocation applies the config file precedence rules.
//
// For the bot (`run`):
//
//  1. --config PATH (or --no-config)
//  2. $ZROK_STARTUP_BOT_CONFIG
//  3. ./.config.yml, `go run` only
//  4. /etc/zrok-startup-bot/config.yml
//  5. os.UserConfigDir()/zrok-startup-bot/config.yml
//  6. <executable dir>/config.yml
//  7. nothing: a ConfigNotFoundError listing every probed path
//
// For every other command that reads the config, step 4 is skipped: helper
// subcommands never pick up the system-wide config.
func ResolveConfigLocation(options ResolveOptions) (ConfigLocation, error) {
	flagPath := strings.TrimSpace(options.FlagPath)
	if options.NoConfig {
		if flagPath != "" {
			return ConfigLocation{}, errors.New(
				"--config and --no-config cannot be used together",
			)
		}
		return ConfigLocation{
			Source:   ConfigSourceNone,
			Usage:    options.Usage,
			Disabled: true,
		}, nil
	}

	// 1. --config PATH
	if flagPath != "" {
		return explicitConfigLocation(
			flagPath, ConfigSourceFlag, options,
		)
	}

	// 2. $ZROK_STARTUP_BOT_CONFIG, which has to point at an existing file
	if envPath, envSet := options.lookupEnv(constants.ConfigPathEnvVar); envSet {
		envPath = strings.TrimSpace(envPath)
		if envPath != "" {
			envLocation, err := explicitConfigLocation(
				envPath, ConfigSourceEnv, options,
			)
			if err != nil {
				return ConfigLocation{}, err
			}
			if !options.configFileExists(envLocation.Path) {
				return ConfigLocation{}, fmt.Errorf(
					"%s is set to %q, but that file does not exist",
					constants.ConfigPathEnvVar, envLocation.Path,
				)
			}
			return envLocation, nil
		}
	}

	probedPaths := make([]string, 0, 4)
	probe := func(candidate string) bool {
		if !options.configFileExists(candidate) {
			probedPaths = append(probedPaths, candidate)
			return false
		}
		return true
	}

	// 3. ./.config.yml, `go run` only
	if options.goRun() {
		cwd, cwdErr := options.cwd()
		if cwdErr != nil {
			return ConfigLocation{}, fmt.Errorf(
				"could not determine the current directory to look for %s: %w",
				constants.GoRunConfigPath, cwdErr,
			)
		}
		candidate := filepath.Join(cwd, constants.GoRunConfigPath)
		if probe(candidate) {
			return ConfigLocation{
				Path:   candidate,
				Source: ConfigSourceGoRunWorkingDir,
				Usage:  options.Usage,
			}, nil
		}
	}

	// 4. /etc/zrok-startup-bot/config.yml, bot only
	if options.Usage == ConfigUsageBot {
		candidate := filepath.Join(constants.SystemConfigDir, constants.ConfigPath)
		if probe(candidate) {
			return ConfigLocation{
				Path:   candidate,
				Source: ConfigSourceSystem,
				Usage:  options.Usage,
			}, nil
		}
	}

	// 5. os.UserConfigDir()/zrok-startup-bot/config.yml
	if userConfigDir, err := options.userConfigDir(); err == nil {
		candidate := filepath.Join(
			userConfigDir, constants.AppConfigDirName, constants.ConfigPath,
		)
		if probe(candidate) {
			return ConfigLocation{
				Path:   candidate,
				Source: ConfigSourceUserConfigDir,
				Usage:  options.Usage,
			}, nil
		}
	}

	// 6. config.yml next to the executable
	if executablePath, err := options.executable(); err == nil {
		candidate := filepath.Join(
			filepath.Dir(executablePath), constants.ConfigPath,
		)
		if probe(candidate) {
			return ConfigLocation{
				Path:   candidate,
				Source: ConfigSourceExecutable,
				Usage:  options.Usage,
			}, nil
		}
	}

	// 7. nothing found
	return ConfigLocation{}, &ConfigNotFoundError{
		Usage:       options.Usage,
		ProbedPaths: probedPaths,
	}
}

// explicitConfigLocation turns a user supplied path into an absolute location.
// Explicit paths do not have to exist yet, but a directory is never a valid
// config file.
func explicitConfigLocation(
	rawPath string, source ConfigSource, options ResolveOptions,
) (ConfigLocation, error) {
	cwd, cwdErr := options.cwd()
	absolutePath, err := resolveAgainstCWD(rawPath, cwd, cwdErr)
	if err != nil {
		return ConfigLocation{}, fmt.Errorf(
			"could not resolve %s path %q: %w", source, rawPath, err,
		)
	}
	if fileInfo, statErr := options.stat(absolutePath); statErr == nil {
		if fileInfo.IsDir() {
			return ConfigLocation{}, fmt.Errorf(
				"%s path %q is a directory, expected a file",
				source, absolutePath,
			)
		}
	}
	return ConfigLocation{
		Path:     absolutePath,
		Source:   source,
		Explicit: true,
		Usage:    options.Usage,
	}, nil
}

// resolveAgainstCWD makes path absolute, treating relative paths as relative to
// cwd rather than to the process working directory.
func resolveAgainstCWD(path, cwd string, cwdErr error) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	if cwdErr != nil {
		return filepath.Abs(path)
	}
	return filepath.Join(cwd, path), nil
}

// activeLocation is the location resolved by the CLI for this process. It is
// set once a subcommand has parsed its --config / --no-config flags.
var activeLocation *ConfigLocation

// SetConfigLocation records the config file the current process should use.
func SetConfigLocation(location ConfigLocation) {
	activeLocation = &location
}

// ResetConfigLocation forgets the recorded location so the next lookup runs
// the default search again.
func ResetConfigLocation() {
	activeLocation = nil
}

// ActiveConfigLocation returns the location chosen by the CLI, resolving the
// search path on first use (as a helper subcommand, i.e. without /etc).
func ActiveConfigLocation() (ConfigLocation, error) {
	if activeLocation != nil {
		return *activeLocation, nil
	}
	location, err := ResolveConfigLocation(ResolveOptions{})
	if err != nil {
		return ConfigLocation{}, err
	}
	activeLocation = &location
	return location, nil
}

// ActiveConfigPath returns the config file path to read, or ErrConfigDisabled
// when --no-config was supplied.
func ActiveConfigPath() (string, error) {
	location, err := ActiveConfigLocation()
	if err != nil {
		return "", err
	}
	if location.Disabled {
		return "", ErrConfigDisabled
	}
	return location.Path, nil
}

// DefaultInitOutputPath is where `init` writes when neither --output nor
// --config is given: the config file the search would pick, otherwise the
// per-user config directory, otherwise ./.config.yml under `go run`.
func DefaultInitOutputPath() string {
	location, err := ResolveConfigLocation(ResolveOptions{Usage: ConfigUsageCLI})
	if err == nil && !location.Disabled {
		return location.Path
	}
	if IsGoRun() {
		if cwd, cwdErr := os.Getwd(); cwdErr == nil {
			return filepath.Join(cwd, constants.GoRunConfigPath)
		}
	}
	if userConfigDir, userConfigDirErr := os.UserConfigDir(); userConfigDirErr == nil {
		return filepath.Join(
			userConfigDir, constants.AppConfigDirName, constants.ConfigPath,
		)
	}
	return constants.ConfigPath
}
