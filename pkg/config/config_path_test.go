package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
)

// fakeEnv builds ResolveOptions that only see the temporary tree of the test.
func fakeEnv(
	t *testing.T, cwd string, env map[string]string,
) ResolveOptions {
	t.Helper()
	return ResolveOptions{
		CWD: cwd,
		LookupEnv: func(key string) (string, bool) {
			value, found := env[key]
			return value, found
		},
		UserConfigDir: func() (string, error) {
			return filepath.Join(cwd, "xdg-does-not-exist"), nil
		},
		Executable: func() (string, error) {
			return filepath.Join(cwd, "bin", "zrok-startup-bot"), nil
		},
	}
}

func writeConfig(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("version: 0.0.0\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestResolveConfigLocationPrecedence(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "project", "nested")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatalf("mkdir cwd: %v", err)
	}

	flagPath := filepath.Join(root, "from-flag.yml")
	envPath := filepath.Join(root, "from-env.yml")
	cwdPath := filepath.Join(cwd, constants.ConfigPath)
	parentPath := filepath.Join(root, "project", constants.ConfigPath)
	xdgPath := filepath.Join(
		root, "xdg", constants.AppConfigDirName, constants.ConfigPath,
	)
	exePath := filepath.Join(root, "bin", constants.ConfigPath)

	writeConfig(t, flagPath)
	writeConfig(t, envPath)
	writeConfig(t, cwdPath)
	writeConfig(t, parentPath)
	writeConfig(t, xdgPath)
	writeConfig(t, exePath)

	xdgUserConfigDir := func() (string, error) {
		return filepath.Join(root, "xdg"), nil
	}
	exeAt := func(dir string) func() (string, error) {
		return func() (string, error) {
			return filepath.Join(root, dir, "zrok-startup-bot"), nil
		}
	}

	testCases := []struct {
		name          string
		options       ResolveOptions
		env           map[string]string
		wantPath      string
		wantSource    ConfigSource
		wantExplicit  bool
		wantFallback  bool
		wantDisabled  bool
		wantErrorText string
	}{
		{
			name:         "flag wins over everything",
			options:      ResolveOptions{FlagPath: flagPath},
			env:          map[string]string{constants.ConfigPathEnvVar: envPath},
			wantPath:     flagPath,
			wantSource:   ConfigSourceFlag,
			wantExplicit: true,
		},
		{
			name:         "env wins over the search",
			options:      ResolveOptions{},
			env:          map[string]string{constants.ConfigPathEnvVar: envPath},
			wantPath:     envPath,
			wantSource:   ConfigSourceEnv,
			wantExplicit: true,
		},
		{
			name:       "cwd is searched before parents",
			options:    ResolveOptions{},
			env:        map[string]string{},
			wantPath:   cwdPath,
			wantSource: ConfigSourceSearch,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			options := testCase.options
			options.CWD = cwd
			options.LookupEnv = func(key string) (string, bool) {
				value, found := testCase.env[key]
				return value, found
			}
			options.UserConfigDir = xdgUserConfigDir
			options.Executable = exeAt("bin")

			location, err := ResolveConfigLocation(options)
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
		})
	}

	t.Run("walk up finds the parent config", func(t *testing.T) {
		if removeErr := os.Remove(cwdPath); removeErr != nil {
			t.Fatalf("remove cwd config: %v", removeErr)
		}
		options := ResolveOptions{
			CWD:           cwd,
			LookupEnv:     func(string) (string, bool) { return "", false },
			UserConfigDir: xdgUserConfigDir,
			Executable:    exeAt("bin"),
		}
		location, err := ResolveConfigLocation(options)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if location.Path != parentPath {
			t.Errorf("path = %q, want %q", location.Path, parentPath)
		}
		if location.Source != ConfigSourceSearch {
			t.Errorf("source = %v, want %v", location.Source, ConfigSourceSearch)
		}
	})

	t.Run("xdg is used when the search finds nothing", func(t *testing.T) {
		if removeErr := os.Remove(parentPath); removeErr != nil {
			t.Fatalf("remove parent config: %v", removeErr)
		}
		options := ResolveOptions{
			CWD:           cwd,
			LookupEnv:     func(string) (string, bool) { return "", false },
			UserConfigDir: xdgUserConfigDir,
			Executable:    exeAt("bin"),
		}
		location, err := ResolveConfigLocation(options)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if location.Path != xdgPath {
			t.Errorf("path = %q, want %q", location.Path, xdgPath)
		}
		if location.Source != ConfigSourceXDG {
			t.Errorf("source = %v, want %v", location.Source, ConfigSourceXDG)
		}
	})

	t.Run("exe relative is the last resort", func(t *testing.T) {
		if removeErr := os.Remove(xdgPath); removeErr != nil {
			t.Fatalf("remove xdg config: %v", removeErr)
		}
		options := ResolveOptions{
			CWD:           cwd,
			LookupEnv:     func(string) (string, bool) { return "", false },
			UserConfigDir: xdgUserConfigDir,
			Executable:    exeAt("bin"),
		}
		location, err := ResolveConfigLocation(options)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if location.Path != exePath {
			t.Errorf("path = %q, want %q", location.Path, exePath)
		}
		if location.Source != ConfigSourceExecutable {
			t.Errorf(
				"source = %v, want %v", location.Source, ConfigSourceExecutable,
			)
		}
	})

	t.Run("nothing found falls back to cwd config.yml", func(t *testing.T) {
		if removeErr := os.Remove(exePath); removeErr != nil {
			t.Fatalf("remove exe config: %v", removeErr)
		}
		options := ResolveOptions{
			CWD:           cwd,
			LookupEnv:     func(string) (string, bool) { return "", false },
			UserConfigDir: xdgUserConfigDir,
			Executable:    exeAt("bin"),
		}
		location, err := ResolveConfigLocation(options)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if location.Path != cwdPath {
			t.Errorf("path = %q, want %q", location.Path, cwdPath)
		}
		if location.Source != ConfigSourceDefault || !location.Fallback {
			t.Errorf(
				"source = %v fallback = %v, want %v/true",
				location.Source, location.Fallback, ConfigSourceDefault,
			)
		}
	})
}

func TestResolveConfigLocationNoConfig(t *testing.T) {
	t.Run("no-config disables loading", func(t *testing.T) {
		location, err := ResolveConfigLocation(ResolveOptions{
			CWD:      t.TempDir(),
			NoConfig: true,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !location.Disabled || location.Path != "" {
			t.Errorf("location = %+v, want disabled with no path", location)
		}
	})

	t.Run("no-config rejects --config", func(t *testing.T) {
		_, err := ResolveConfigLocation(ResolveOptions{
			FlagPath: "config.yml",
			NoConfig: true,
		})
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
		root := t.TempDir()
		missing := filepath.Join(root, "missing.yml")
		location, err := ResolveConfigLocation(ResolveOptions{
			CWD:      root,
			FlagPath: missing,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if location.Path != missing || !location.Explicit {
			t.Errorf("location = %+v, want explicit %q", location, missing)
		}
	})

	t.Run("relative paths are made absolute", func(t *testing.T) {
		root := t.TempDir()
		location, err := ResolveConfigLocation(ResolveOptions{
			CWD:      root,
			FlagPath: "sub/other.yml",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !filepath.IsAbs(location.Path) {
			t.Errorf("path %q should be absolute", location.Path)
		}
		if location.Path != filepath.Join(root, "sub", "other.yml") {
			t.Errorf("path = %q, want the cwd relative path", location.Path)
		}
	})

	t.Run("a directory is not a config file", func(t *testing.T) {
		root := t.TempDir()
		_, err := ResolveConfigLocation(ResolveOptions{
			CWD:      root,
			FlagPath: root,
		})
		if err == nil {
			t.Fatal("expected an error for a directory config path")
		}
		if !strings.Contains(err.Error(), "directory") {
			t.Errorf("error %q should explain the directory mismatch", err)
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

	root := t.TempDir()
	configPath := filepath.Join(root, constants.ConfigPath)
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

	t.Run("creates the fallback config", func(t *testing.T) {
		ResetConfigLocation()
		root := t.TempDir()
		configPath := filepath.Join(root, constants.ConfigPath)
		SetConfigLocation(ConfigLocation{
			Path:     configPath,
			Source:   ConfigSourceDefault,
			Fallback: true,
		})
		loaded, err := InitializeConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if loaded.Version != GenerateNewConfig().Version {
			t.Errorf("version = %q, want the current version", loaded.Version)
		}
		if _, statErr := os.Stat(configPath); statErr != nil {
			t.Errorf("expected %s to be created: %v", configPath, statErr)
		}
	})

	t.Run("explicit config must exist", func(t *testing.T) {
		ResetConfigLocation()
		root := t.TempDir()
		configPath := filepath.Join(root, "explicit.yml")
		SetConfigLocation(ConfigLocation{
			Path:     configPath,
			Source:   ConfigSourceFlag,
			Explicit: true,
		})
		_, err := InitializeConfig()
		if err == nil {
			t.Fatal("expected an error for a missing explicit config")
		}
		if !strings.Contains(err.Error(), configPath) {
			t.Errorf("error %q should name %s", err, configPath)
		}
		if _, statErr := os.Stat(configPath); !os.IsNotExist(statErr) {
			t.Errorf("%s should not be created implicitly", configPath)
		}
	})
}
