package constants

const CurrentVersion string = "1.1.1"

// ConfigPath is the config file name used in the system-wide, per-user and
// executable-relative locations.
const ConfigPath string = "config.yml"

// GoRunConfigPath is the config file name honoured in the current directory,
// and only when the binary was started with `go run` (see config.IsGoRun).
const GoRunConfigPath string = ".config.yml"

// ConfigPathEnvVar holds an explicit path to the config file. It takes
// precedence over the config file search, but not over --config.
const ConfigPathEnvVar string = "ZROK_STARTUP_BOT_CONFIG"

// AppConfigDirName is the per-application directory under os.UserConfigDir()
// (i.e. $XDG_CONFIG_HOME on Linux) and under /etc for the system-wide config.
const AppConfigDirName string = "zrok-startup-bot"

// SystemConfigDir is only consulted by the bot itself (`run`), not by the
// helper subcommands.
const SystemConfigDir string = "/etc/" + AppConfigDirName
