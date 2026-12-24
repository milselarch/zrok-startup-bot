package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
)

const (
	testCWD     = "/work/project"
	testHomeDir = "/home/tester/.config"
	testExeDir  = "/opt/zrok-startup-bot/bin"
)

var (
	testGoRunPath  = filepath.Join(testCWD, constants.GoRunConfigPath)
	testEnvPath    = "/work/secrets/bot-config.yml"
	testFlagPath   = "/work/secrets/flag-config.yml"
	testSystemPath = filepath.Join(
		constants.SystemConfigDir, constants.ConfigPath,
	)
	testUserPath = filepath.Join(
		testHomeDir, constants.AppConfigDirName, constants.ConfigPath,
	)
	testExePath = filepath.Join(testExeDir, constants.ConfigPath)
)

// fakeFilesystem is a Stat implementation backed by a path set, so the tests can
// exercise /etc without touching the host.
type fakeFilesystem map[string]bool // path -> is directory

func (fakeFS fakeFilesystem) Stat(path string) (os.FileInfo, error) {
	isDir, found := fakeFS[filepath.Clean(path)]
	if !found {
		return nil, &os.PathError{
			Op: "stat", Path: path, Err: os.ErrNotExist,
		}
	}
	return fakeFileInfo{name: filepath.Base(path), dir: isDir}, nil
}

type fakeFileInfo struct {
	name string
	dir  bool
}

func (fileInfo fakeFileInfo) Name() string { return fileInfo.name }
func (fileInfo fakeFileInfo) Size() int64  { return 0 }
func (fileInfo fakeFileInfo) Mode() os.FileMode {
	if fileInfo.dir {
		return os.ModeDir | 0o755
	}
	return 0o600
}
func (fileInfo fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (fileInfo fakeFileInfo) IsDir() bool        { return fileInfo.dir }
func (fileInfo fakeFileInfo) Sys() any           { return nil }

// resolveFixture describes one fake environment for ResolveConfigLocation.
type resolveFixture struct {
	existing      []string
	directories   []string
	envPath       string
	envSet        bool
	goRun         bool
	usage         ConfigUsage
	flagPath      string
	noConfig      bool
	noUserConfig  bool
	noExecutable  bool
	userConfigDir string
	exePath       string
}

func (fixture resolveFixture) options() ResolveOptions {
	fakeFS := fakeFilesystem{}
	for _, path := range fixture.existing {
		fakeFS[filepath.Clean(path)] = false
	}
	for _, path := range fixture.directories {
		fakeFS[filepath.Clean(path)] = true
	}
	userConfigDir := fixture.userConfigDir
	if userConfigDir == "" {
		userConfigDir = testHomeDir
	}
	exePath := fixture.exePath
	if exePath == "" {
		exePath = filepath.Join(testExeDir, "zrok-startup-bot")
	}
	options := ResolveOptions{
		CWD:      testCWD,
		Usage:    fixture.usage,
		FlagPath: fixture.flagPath,
		NoConfig: fixture.noConfig,
		LookupEnv: func(key string) (string, bool) {
			if key != constants.ConfigPathEnvVar {
				return "", false
			}
			return fixture.envPath, fixture.envSet
		},
		Stat:  fakeFS.Stat,
		GoRun: func() bool { return fixture.goRun },
	}
	if !fixture.noUserConfig {
		options.UserConfigDir = func() (string, error) {
			return userConfigDir, nil
		}
	} else {
		options.UserConfigDir = func() (string, error) {
			return "", errors.New("no user config dir")
		}
	}
	if !fixture.noExecutable {
		options.Executable = func() (string, error) {
			return exePath, nil
		}
	} else {
		options.Executable = func() (string, error) {
			return "", errors.New("no executable path")
		}
	}
	return options
}

func TestResolveConfigLocationOrder(t *testing.T) {
	allLocations := []string{
		testGoRunPath, testEnvPath, testFlagPath, testSystemPath, testUserPath,
		testExePath,
	}

	testCases := []struct {
		name         string
		fixture      resolveFixture
		wantPath     string
		wantSource   ConfigSource
		wantExplicit bool
	}{
		{
			name: "bot: --config beats everything",
			fixture: resolveFixture{
				usage:    ConfigUsageBot,
				flagPath: testFlagPath,
				envPath:  testEnvPath,
				envSet:   true,
				goRun:    true,
				existing: allLocations,
			},
			wantPath:     testFlagPath,
			wantSource:   ConfigSourceFlag,
			wantExplicit: true,
		},
		{
			name: "bot: env beats the search path",
			fixture: resolveFixture{
				usage:    ConfigUsageBot,
				envPath:  testEnvPath,
				envSet:   true,
				goRun:    true,
				existing: allLocations,
			},
			wantPath:     testEnvPath,
			wantSource:   ConfigSourceEnv,
			wantExplicit: true,
		},
		{
			name: "bot: go run prefers ./.config.yml over /etc",
			fixture: resolveFixture{
				usage:    ConfigUsageBot,
				goRun:    true,
				existing: allLocations,
			},
			wantPath:   testGoRunPath,
			wantSource: ConfigSourceGoRunWorkingDir,
		},
		{
			name: "bot: go build skips ./.config.yml",
			fixture: resolveFixture{
				usage:    ConfigUsageBot,
				goRun:    false,
				existing: allLocations,
			},
			wantPath:   testSystemPath,
			wantSource: ConfigSourceSystem,
		},
		{
			name: "bot: user config dir when /etc is missing",
			fixture: resolveFixture{
				usage:    ConfigUsageBot,
				goRun:    false,
				existing: []string{testUserPath, testExePath},
			},
			wantPath:   testUserPath,
			wantSource: ConfigSourceUserConfigDir,
		},
		{
			name: "bot: executable relative is the last resort",
			fixture: resolveFixture{
				usage:    ConfigUsageBot,
				goRun:    false,
				existing: []string{testExePath},
			},
			wantPath:   testExePath,
			wantSource: ConfigSourceExecutable,
		},
		{
			name: "cli: /etc is never used",
			fixture: resolveFixture{
				usage:    ConfigUsageCLI,
				goRun:    false,
				existing: allLocations,
			},
			wantPath:   testUserPath,
			wantSource: ConfigSourceUserConfigDir,
		},
		{
			name: "cli: go run uses ./.config.yml",
			fixture: resolveFixture{
				usage:    ConfigUsageCLI,
				goRun:    true,
				existing: allLocations,
			},
			wantPath:   testGoRunPath,
			wantSource: ConfigSourceGoRunWorkingDir,
		},
		{
			name: "cli: executable relative fallback",
			fixture: resolveFixture{
				usage:    ConfigUsageCLI,
				goRun:    true,
				existing: []string{testExePath},
			},
			wantPath:   testExePath,
			wantSource: ConfigSourceExecutable,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			location, err := ResolveConfigLocation(testCase.fixture.options())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if location.Path != testCase.wantPath {
				t.Errorf("path = %q, want %q", location.Path, testCase.wantPath)
			}
			if location.Source != testCase.wantSource {
				t.Errorf(
					"source = %v, want %v", location.Source, testCase.wantSource,
				)
			}
			if location.Explicit != testCase.wantExplicit {
				t.Errorf(
					"explicit = %v, want %v",
					location.Explicit, testCase.wantExplicit,
				)
			}
			if location.Usage != testCase.fixture.usage {
				t.Errorf(
					"usage = %v, want %v",
					location.Usage, testCase.fixture.usage,
				)
			}
		})
	}
}

func TestResolveConfigLocationEnvMustExist(t *testing.T) {
	missingPath := "/work/secrets/missing.yml"
	_, err := ResolveConfigLocation(resolveFixture{
		usage:   ConfigUsageBot,
		envPath: missingPath,
		envSet:  true,
		goRun:   true,
		// every other location exists: a set-but-missing env path must still fail
		existing: []string{testGoRunPath, testSystemPath, testUserPath},
	}.options())
	if err == nil {
		t.Fatal("expected an error for a set-but-missing " + constants.ConfigPathEnvVar)
	}
	var notFoundError *ConfigNotFoundError
	if errors.As(err, &notFoundError) {
		t.Errorf("expected the env path error, got %v", notFoundError)
	}
	for _, expected := range []string{constants.ConfigPathEnvVar, missingPath} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("error %q should mention %q", err, expected)
		}
	}
}

func TestResolveConfigLocationNotFound(t *testing.T) {
	testCases := []struct {
		name           string
		usage          ConfigUsage
		goRun          bool
		wantProbedPath []string
	}{
		{
			name:  "bot probes all four locations",
			usage: ConfigUsageBot,
			goRun: true,
			wantProbedPath: []string{
				testGoRunPath, testSystemPath, testUserPath, testExePath,
			},
		},
		{
			name:  "go build skips the working directory",
			usage: ConfigUsageBot,
			goRun: false,
			wantProbedPath: []string{
				testSystemPath, testUserPath, testExePath,
			},
		},
		{
			name:  "cli probes three locations",
			usage: ConfigUsageCLI,
			goRun: true,
			wantProbedPath: []string{
				testGoRunPath, testUserPath, testExePath,
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := ResolveConfigLocation(resolveFixture{
				usage: testCase.usage,
				goRun: testCase.goRun,
			}.options())
			if err == nil {
				t.Fatal("expected a not-found error")
			}
			var notFoundError *ConfigNotFoundError
			if !errors.As(err, &notFoundError) {
				t.Fatalf("error = %v, want *ConfigNotFoundError", err)
			}
			if notFoundError.Usage != testCase.usage {
				t.Errorf(
					"usage = %v, want %v", notFoundError.Usage, testCase.usage,
				)
			}
			if len(notFoundError.ProbedPaths) != len(testCase.wantProbedPath) {
				t.Fatalf(
					"probed = %v, want %v",
					notFoundError.ProbedPaths, testCase.wantProbedPath,
				)
			}
			for i, probedPath := range notFoundError.ProbedPaths {
				if probedPath != testCase.wantProbedPath[i] {
					t.Errorf(
						"probed[%d] = %q, want %q",
						i, probedPath, testCase.wantProbedPath[i],
					)
				}
				if !strings.Contains(err.Error(), probedPath) {
					t.Errorf("error %q should name the probed path %q", err, probedPath)
				}
			}
			if !strings.Contains(err.Error(), "zrok-startup-bot init") {
				t.Errorf("error %q should point at the init subcommand", err)
			}
		})
	}

	t.Run("skipped user config dir is not reported", func(t *testing.T) {
		_, err := ResolveConfigLocation(resolveFixture{
			usage:        ConfigUsageCLI,
			goRun:        false,
			noUserConfig: true,
		}.options())
		var notFoundError *ConfigNotFoundError
		if !errors.As(err, &notFoundError) {
			t.Fatalf("error = %v, want *ConfigNotFoundError", err)
		}
		if len(notFoundError.ProbedPaths) != 1 ||
			notFoundError.ProbedPaths[0] != testExePath {
			t.Errorf(
				"probed = %v, want only %q",
				notFoundError.ProbedPaths, testExePath,
			)
		}
	})
}

func TestIsGoRun(t *testing.T) {
	// `go test` binaries live at <tmp>/go-build<n>/b<nnn>/<pkg>.test, while
	// `go run` puts the binary in <tmp>/go-build<n>/b<nnn>/exe/<binary>, so a
	// test binary must never be mistaken for a `go run` build.
	if IsGoRun() {
		t.Error("a go test binary should not be treated as a `go run` build")
	}
}

func TestResolveConfigLocationNoConfig(t *testing.T) {
	t.Run("no-config disables loading", func(t *testing.T) {
		location, err := ResolveConfigLocation(resolveFixture{
			usage:    ConfigUsageBot,
			noConfig: true,
			goRun:    true,
			existing: []string{testGoRunPath},
		}.options())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !location.Disabled || location.Path != "" {
			t.Errorf("location = %+v, want disabled with no path", location)
		}
	})

	t.Run("no-config rejects --config", func(t *testing.T) {
		_, err := ResolveConfigLocation(resolveFixture{
			noConfig: true,
			flagPath: "config.yml",
		}.options())
		if err == nil {
			t.Fatal("expected an error when --config and --no-config are mixed")
		}
		if !strings.Contains(err.Error(), "--no-config") {
			t.Errorf("error %q should mention --no-config", err)
		}
	})
}

func TestResolveConfigLocationExplicitPath(t *testing.T) {
	t.Run("missing explicit path is accepted verbatim", func(t *testing.T) {
		location, err := ResolveConfigLocation(resolveFixture{
			flagPath: filepath.Join(testCWD, "missing.yml"),
		}.options())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !location.Explicit {
			t.Errorf("location = %+v, want an explicit location", location)
		}
	})

	t.Run("relative paths are resolved against the cwd", func(t *testing.T) {
		location, err := ResolveConfigLocation(resolveFixture{
			flagPath: "sub/other.yml",
		}.options())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantPath := filepath.Join(testCWD, "sub", "other.yml")
		if location.Path != wantPath {
			t.Errorf("path = %q, want %q", location.Path, wantPath)
		}
	})

	t.Run("a directory is not a config file", func(t *testing.T) {
		_, err := ResolveConfigLocation(resolveFixture{
			flagPath:    testCWD,
			directories: []string{testCWD},
		}.options())
		if err == nil {
			t.Fatal("expected an error for a directory config path")
		}
		if !strings.Contains(err.Error(), "directory") {
			t.Errorf("error %q should explain the directory mismatch", err)
		}
	})

	t.Run("a directory named config.yml is skipped", func(t *testing.T) {
		location, err := ResolveConfigLocation(resolveFixture{
			usage:       ConfigUsageCLI,
			goRun:       true,
			directories: []string{testGoRunPath},
			existing:    []string{testUserPath},
		}.options())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if location.Path != testUserPath {
			t.Errorf("path = %q, want %q", location.Path, testUserPath)
		}
	})
}

func TestActiveConfigPath(t *testing.T) {
	t.Cleanup(ResetConfigLocation)

	ResetConfigLocation()
	SetConfigLocation(ConfigLocation{Disabled: true})
	if _, err := ActiveConfigPath(); err != ErrConfigDisabled {
		t.Errorf("error = %v, want ErrConfigDisabled", err)
	}

	configPath := filepath.Join(testCWD, constants.ConfigPath)
	SetConfigLocation(ConfigLocation{Path: configPath, Source: ConfigSourceFlag})
	activePath, err := ActiveConfigPath()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if activePath != configPath {
		t.Errorf("path = %q, want %q", activePath, configPath)
	}
}

func TestInitializeConfig(t *testing.T) {
	t.Cleanup(ResetConfigLocation)

	t.Run("loads the resolved config", func(t *testing.T) {
		ResetConfigLocation()
		configPath := filepath.Join(t.TempDir(), constants.ConfigPath)
		configYAML := "version: 0.0.0\ntelegram_bot_secret: 123:abc\n" +
			"chat_whitelist: []\nshare_requests: []\n"
		if err := os.WriteFile(configPath, []byte(configYAML), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		SetConfigLocation(ConfigLocation{Path: configPath, Source: ConfigSourceFlag})
		loaded, err := InitializeConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loaded.TelegramBotSecret != "123:abc" {
			t.Errorf("secret = %q, want %q", loaded.TelegramBotSecret, "123:abc")
		}
	})

	t.Run("a missing config is an error, never created", func(t *testing.T) {
		ResetConfigLocation()
		configPath := filepath.Join(t.TempDir(), constants.ConfigPath)
		SetConfigLocation(ConfigLocation{
			Path:     configPath,
			Source:   ConfigSourceFlag,
			Explicit: true,
		})
		_, err := InitializeConfig()
		if err == nil {
			t.Fatal("expected an error for a missing config")
		}
		if !strings.Contains(err.Error(), configPath) {
			t.Errorf("error %q should name %s", err, configPath)
		}
		if !strings.Contains(err.Error(), "zrok-startup-bot init") {
			t.Errorf("error %q should point at the init subcommand", err)
		}
		if _, statErr := os.Stat(configPath); !os.IsNotExist(statErr) {
			t.Errorf("%s should not be created implicitly", configPath)
		}
	})

	t.Run("no config location is resolved implicitly", func(t *testing.T) {
		ResetConfigLocation()
		SetConfigLocation(ConfigLocation{Disabled: true})
		if _, err := InitializeConfig(); err != ErrConfigDisabled {
			t.Errorf("error = %v, want ErrConfigDisabled", err)
		}
	})
}
