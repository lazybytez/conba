// Package config loads and validates conba's configuration from YAML files,
// environment variables, and built-in defaults using Viper.
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/support/precondition"
	"github.com/spf13/viper"
)

// Supported log levels.
const (
	LogLevelDebug = "debug"
	LogLevelInfo  = "info"
	LogLevelWarn  = "warn"
	LogLevelError = "error"
)

// Supported runtime types.
const (
	RuntimeTypeDocker = "docker"
)

// DefaultDockerHost is the default Docker daemon socket path.
const DefaultDockerHost = "unix:///var/run/docker.sock"

// DefaultResticBinary is the default restic binary name.
const DefaultResticBinary = "restic"

// DefaultLockTimeout is how long restic waits for the lock of another host.
const DefaultLockTimeout = 10 * time.Minute

// Directories searched for conba.yaml when no path is given. The working
// directory is not one of them, so it has no influence on a privileged run.
const (
	userConfigDir   = "$HOME/.config/conba"
	systemConfigDir = "/etc/conba"
)

// configLocations tells the user where a setting can come from.
const configLocations = "set it in the config file (pass it with -c, or place conba.yaml in " +
	userConfigDir + " or " + systemConfigDir + ")"

// ErrInvalidLogLevel indicates a log level value that is not supported.
var ErrInvalidLogLevel = precondition.New("invalid log level")

// ErrInvalidFilterPattern indicates a regex pattern that failed to compile.
var ErrInvalidFilterPattern = precondition.New("invalid filter pattern")

// ErrInvalidRuntimeType indicates a runtime type value that is not supported.
var ErrInvalidRuntimeType = precondition.New("invalid runtime type")

// ErrInvalidHostname indicates a host name that cannot be part of a tag.
var ErrInvalidHostname = precondition.New("invalid hostname")

// ErrInvalidRetention indicates a retention value below zero.
var ErrInvalidRetention = precondition.New("invalid retention")

// ErrInvalidLockTimeout indicates a lock timeout below zero.
var ErrInvalidLockTimeout = precondition.New("invalid restic.lock_timeout")

// ErrMissingRepository indicates restic.repository is not configured.
var ErrMissingRepository = precondition.New(
	"restic.repository is required but not configured",
)

// ErrMissingPassword indicates neither restic.password nor
// restic.password_file is configured.
var ErrMissingPassword = precondition.New(
	"restic.password or restic.password_file is required but not configured",
)

// Config is the top-level configuration structure for conba.
type Config struct {
	// Hostname names this host in the snapshots. It is that of the system when
	// the config does not set it.
	Hostname          string                  `mapstructure:"hostname"`
	Logging           LoggingConfig           `mapstructure:"logging"`
	Output            OutputConfig            `mapstructure:"output"`
	Runtime           RuntimeConfig           `mapstructure:"runtime"`
	Discovery         DiscoveryConfig         `mapstructure:"discovery"`
	Restic            ResticConfig            `mapstructure:"restic"`
	Retention         RetentionConfig         `mapstructure:"retention"`
	PreBackupCommands PreBackupCommandsConfig `mapstructure:"pre_backup_commands"`
}

// RetentionConfig holds snapshot retention policy fields.
// Each field defaults to zero (no retention dimension).
type RetentionConfig struct {
	KeepDaily   int `mapstructure:"keep_daily"`
	KeepWeekly  int `mapstructure:"keep_weekly"`
	KeepMonthly int `mapstructure:"keep_monthly"`
	KeepYearly  int `mapstructure:"keep_yearly"`
}

// IsEmpty reports whether no retention dimension is configured. An empty
// policy means the caller has expressed no retention rules at all and
// callers should treat this as "no policy" rather than "keep zero of each".
func (r RetentionConfig) IsEmpty() bool {
	return r.KeepDaily == 0 &&
		r.KeepWeekly == 0 &&
		r.KeepMonthly == 0 &&
		r.KeepYearly == 0
}

func (r RetentionConfig) validate() error {
	if min(r.KeepDaily, r.KeepWeekly, r.KeepMonthly, r.KeepYearly) < 0 {
		return fmt.Errorf("%w: the keep_* values must not be negative", ErrInvalidRetention)
	}

	return nil
}

// PreBackupCommandsConfig holds configuration for commands executed inside
// containers before each backup.
type PreBackupCommandsConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// ResticConfig holds restic repository and authentication configuration.
type ResticConfig struct {
	Binary       string            `mapstructure:"binary"`
	Repository   string            `mapstructure:"repository"`
	Password     string            `mapstructure:"password"`
	PasswordFile string            `mapstructure:"password_file"`
	LockTimeout  time.Duration     `mapstructure:"lock_timeout"`
	Environment  map[string]string `mapstructure:"environment"`
}

// Validate checks that the restic configuration has the minimum required
// fields to interact with a repository. Commands that need restic should
// call this before constructing a client.
func (r ResticConfig) Validate() error {
	if r.Repository == "" {
		return fmt.Errorf(
			"%w: %s or via CONBA_RESTIC_REPOSITORY",
			ErrMissingRepository, configLocations,
		)
	}

	if r.Password == "" && r.PasswordFile == "" {
		return fmt.Errorf(
			"%w: %s or via CONBA_RESTIC_PASSWORD",
			ErrMissingPassword, configLocations,
		)
	}

	return nil
}

// DiscoveryConfig holds container discovery and filtering settings.
type DiscoveryConfig struct {
	OptInOnly bool       `mapstructure:"opt_in_only"`
	Include   FilterList `mapstructure:"include"`
	Exclude   FilterList `mapstructure:"exclude"`
}

// FilterList holds exact matches and regex patterns for container filtering.
type FilterList struct {
	Names        []string `mapstructure:"names"`
	NamePatterns []string `mapstructure:"name_patterns"`
	IDs          []string `mapstructure:"ids"`
	IDPatterns   []string `mapstructure:"id_patterns"`
}

// RuntimeConfig holds runtime environment configuration.
type RuntimeConfig struct {
	Type   string       `mapstructure:"type"`
	Docker DockerConfig `mapstructure:"docker"`
}

// DockerConfig holds Docker-specific runtime configuration.
type DockerConfig struct {
	Host string `mapstructure:"host"`
}

// LoggingConfig holds logging-related configuration values.
type LoggingConfig struct {
	Level string `mapstructure:"level"`
}

// OutputConfig holds command-output rendering configuration. Format drives
// both the result stream and the diagnostic logger encoding.
type OutputConfig struct {
	Format string `mapstructure:"format"`
}

// Load reads configuration from the given file path, or from conba.yaml in the
// user or system config directory when cfgFile is empty. Environment variables
// and built-in defaults complete it. A key that conba does not know is
// an error. It returns the validated configuration.
func Load(cfgFile string) (*Config, error) {
	viperInstance := viper.New()

	setDefaults(viperInstance)

	viperInstance.SetEnvPrefix("CONBA")
	viperInstance.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viperInstance.AutomaticEnv()

	err := readConfigFile(viperInstance, cfgFile)
	if err != nil {
		return nil, err
	}

	var cfg Config

	err = viperInstance.UnmarshalExact(&cfg)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	err = cfg.validate()
	if err != nil {
		return nil, err
	}

	if cfg.Hostname == "" {
		cfg.Hostname, err = os.Hostname()
		if err != nil {
			return nil, fmt.Errorf("read the host name, set hostname in the config: %w", err)
		}
	}

	return &cfg, nil
}

func readConfigFile(viperInstance *viper.Viper, cfgFile string) error {
	if cfgFile != "" {
		viperInstance.SetConfigFile(cfgFile)

		err := viperInstance.ReadInConfig()
		if err != nil {
			return fmt.Errorf("reading config: %w", err)
		}

		return nil
	}

	viperInstance.SetConfigName("conba")
	viperInstance.SetConfigType("yaml")
	viperInstance.AddConfigPath(userConfigDir)
	viperInstance.AddConfigPath(systemConfigDir)

	err := viperInstance.ReadInConfig()
	if err == nil {
		return nil
	}

	_, notFound := errors.AsType[viper.ConfigFileNotFoundError](err)
	if !notFound {
		return fmt.Errorf("reading config: %w", err)
	}

	return nil
}

// setDefaults registers default values for every config key. Keys that
// have no meaningful default still get a zero value here so viper's
// AutomaticEnv knows the key exists and can populate it from CONBA_*
// env vars during Unmarshal. Without a registered key, env-only loading
// silently leaves the field empty.
func setDefaults(viperInstance *viper.Viper) {
	viperInstance.SetDefault("hostname", "")
	viperInstance.SetDefault("logging.level", LogLevelInfo)
	viperInstance.SetDefault("output.format", string(report.ModeText))
	viperInstance.SetDefault("runtime.type", RuntimeTypeDocker)
	viperInstance.SetDefault("runtime.docker.host", DefaultDockerHost)
	viperInstance.SetDefault("discovery.opt_in_only", false)
	viperInstance.SetDefault("restic.binary", DefaultResticBinary)
	viperInstance.SetDefault("restic.repository", "")
	viperInstance.SetDefault("restic.password", "")
	viperInstance.SetDefault("restic.password_file", "")
	viperInstance.SetDefault("restic.lock_timeout", DefaultLockTimeout)
	viperInstance.SetDefault("retention.keep_daily", 0)
	viperInstance.SetDefault("retention.keep_weekly", 0)
	viperInstance.SetDefault("retention.keep_monthly", 0)
	viperInstance.SetDefault("retention.keep_yearly", 0)
	viperInstance.SetDefault("pre_backup_commands.enabled", false)
}

func (c *Config) validate() error {
	if strings.ContainsAny(c.Hostname, ", \t\n") {
		return fmt.Errorf(
			"%w: %q must not contain commas or spaces",
			ErrInvalidHostname,
			c.Hostname,
		)
	}

	switch c.Logging.Level {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
	default:
		return fmt.Errorf(
			"%w: %q must be one of %s, %s, %s, %s",
			ErrInvalidLogLevel,
			c.Logging.Level,
			LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError,
		)
	}

	_, err := report.ParseMode(c.Output.Format)
	if err != nil {
		return fmt.Errorf("output.format: %w", err)
	}

	if c.Runtime.Type != RuntimeTypeDocker {
		return fmt.Errorf(
			"%w: %q must be %q",
			ErrInvalidRuntimeType,
			c.Runtime.Type,
			RuntimeTypeDocker,
		)
	}

	err = c.Retention.validate()
	if err != nil {
		return err
	}

	if c.Restic.LockTimeout < 0 {
		return fmt.Errorf(
			"%w: %s must not be negative",
			ErrInvalidLockTimeout,
			c.Restic.LockTimeout,
		)
	}

	err = validateFilterPatterns(c.Discovery.Include)
	if err != nil {
		return fmt.Errorf("discovery.include: %w", err)
	}

	err = validateFilterPatterns(c.Discovery.Exclude)
	if err != nil {
		return fmt.Errorf("discovery.exclude: %w", err)
	}

	return nil
}

func validateFilterPatterns(list FilterList) error {
	for _, pattern := range list.NamePatterns {
		_, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf(
				"%w: name_patterns %q: %w",
				ErrInvalidFilterPattern, pattern, err,
			)
		}
	}

	for _, pattern := range list.IDPatterns {
		_, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf(
				"%w: id_patterns %q: %w",
				ErrInvalidFilterPattern, pattern, err,
			)
		}
	}

	return nil
}
