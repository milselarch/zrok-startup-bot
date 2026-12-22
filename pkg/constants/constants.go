package constants

const CurrentVersion string = "1.1.1"

// ConfigPath is the file name looked for by the config file search.
const ConfigPath string = "config.yml"

// ConfigPathEnvVar holds an explicit path to the config file, taking
// precedence over the config file search (but not over --config).
const ConfigPathEnvVar string = "APP_CONFIG"

// AppConfigDirName is the per-application directory under $XDG_CONFIG_HOME.
const AppConfigDirName string = "zrok-startup-bot"
