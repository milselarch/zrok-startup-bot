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

// ConfigSource identifies where the config file path came from, so logs and
// error messages can explain why a particular file was picked.
type ConfigSource int

const (
	// ConfigSourceFlag means the path came from --config PATH.
	ConfigSourceFlag ConfigSource = iota
	// ConfigSourceEnv means the path came from $APP_CONFIG.
	ConfigSourceEnv
	// ConfigSourceSearch means config.yml was found in the cwd or a parent.
	ConfigSourceSearch
	// ConfigSourceXDG means the path came from $XDG_CONFIG_HOME.
	ConfigSourceXDG
	// ConfigSourceExecutable means config.yml was found next to the binary.
	ConfigSourceExecutable
	// ConfigSourceDefault means nothing was found and ./config.yml is used.
	ConfigSourceDefault
	// ConfigSourceNone means --no-config was supplied.
	ConfigSourceNone
)

func (source ConfigSource) String() string {
	switch source {
	case ConfigSourceFlag:
		return "--config"
	case ConfigSourceEnv:
		return "$APP_CONFIG"
	case ConfigSourceSearch:
		return "config.yml in the current directory or a parent"
	case ConfigSourceXDG:
		return "$XDG_CONFIG_HOME/" + constants.AppConfigDirName
	case ConfigSourceExecutable:
		return "next to the executable"
	case ConfigSourceDefault:
		return "default path"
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
	// Explicit marks paths named by the user (--config / $APP_CONFIG) as
	// opposed to discovered ones: a missing explicit config is an error, while
	// a missing fallback config is created on demand by InitializeConfig.
	Explicit bool
	// Fallback marks the default path used when no config file was found.
	Fallback bool
}

// Describe explains why this path was selected, for logs and error messages.
func (location ConfigLocation) Describe() string {
	if location.Disabled {
		return "disabled with --no-config"
	}
	if location.Fallback {
		return "default path, no config file found"
	}
	return "from " + location.Source.String()
}

func (location ConfigLocation) String() string {
	if location.Disabled {
		return "no config file (--no-config)"
	}
	return fmt.Sprintf("%s (%s)", location.Path, location.Describe())
}

// ResolveOptions controls ResolveConfigLocation. The zero value performs the
// real lookup; the hooks exist so the precedence rules can be tested.
type ResolveOptions struct {
	// FlagPath is the value of --config, when supplied.
	FlagPath string
	// NoConfig is set when --no-config was supplied.
	NoConfig bool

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

// ResolveConfigLocation applies the config file precedence rules:
//
//  1. --config PATH (and --no-config)
//  2. $APP_CONFIG
//  3. ./config.yml, walking up from the current directory
//  4. $XDG_CONFIG_HOME/zrok-startup-bot/config.yml
//  5. config.yml next to the executable
//
// When nothing is found the default ./config.yml (in the cwd) is returned with
// Fallback set, so `run` can keep creating an empty config on first use.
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
			Disabled: true,
		}, nil
	}

	cwd, cwdErr := options.cwd()

	// 1. --config PATH
	if flagPath != "" {
		return explicitConfigLocation(
			flagPath, ConfigSourceFlag, cwd, cwdErr, options,
		)
	}

	// 2. $APP_CONFIG
	if envPath, envSet := options.lookupEnv(constants.ConfigPathEnvVar); envSet {
		envPath = strings.TrimSpace(envPath)
		if envPath != "" {
			return explicitConfigLocation(
				envPath, ConfigSourceEnv, cwd, cwdErr, options,
			)
		}
	}

	// 3. ./config.yml, walking up from the cwd
	if cwdErr == nil {
		for dir := cwd; ; {
			candidate := filepath.Join(dir, constants.ConfigPath)
			if options.configFileExists(candidate) {
				return ConfigLocation{
					Path:   candidate,
					Source: ConfigSourceSearch,
				}, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	// 4. $XDG_CONFIG_HOME/zrok-startup-bot/config.yml
	if userConfigDir, err := options.userConfigDir(); err == nil {
		candidate := filepath.Join(
			userConfigDir, constants.AppConfigDirName, constants.ConfigPath,
		)
		if options.configFileExists(candidate) {
			return ConfigLocation{
				Path:   candidate,
				Source: ConfigSourceXDG,
			}, nil
		}
	}

	// 5. config.yml next to the executable
	if executablePath, err := options.executable(); err == nil {
		candidate := filepath.Join(
			filepath.Dir(executablePath), constants.ConfigPath,
		)
		if options.configFileExists(candidate) {
			return ConfigLocation{
				Path:   candidate,
				Source: ConfigSourceExecutable,
			}, nil
		}
	}

	if cwdErr != nil {
		return ConfigLocation{}, fmt.Errorf(
			"could not determine the current directory to locate %s: %w",
			constants.ConfigPath, cwdErr,
		)
	}

	// nothing found: keep the historical behaviour of using ./config.yml
	return ConfigLocation{
		Path:     filepath.Join(cwd, constants.ConfigPath),
		Source:   ConfigSourceDefault,
		Fallback: true,
	}, nil
}

// explicitConfigLocation turns a user supplied path into an absolute location,
// resolving relative paths against cwd. Explicit paths do not have to exist
// yet, but a directory is never a valid config file.
func explicitConfigLocation(
	rawPath string, source ConfigSource, cwd string, cwdErr error,
	options ResolveOptions,
) (ConfigLocation, error) {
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
// default search path on first use.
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
