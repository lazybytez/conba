package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/report"
)

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Logging.Level != config.LogLevelInfo {
		t.Errorf("Logging.Level = %q, want %q", cfg.Logging.Level, config.LogLevelInfo)
	}

	if cfg.Output.Format != string(report.ModeText) {
		t.Errorf("Output.Format = %q, want %q", cfg.Output.Format, string(report.ModeText))
	}

	if cfg.Runtime.Type != config.RuntimeTypeDocker {
		t.Errorf("Runtime.Type = %q, want %q", cfg.Runtime.Type, config.RuntimeTypeDocker)
	}

	if cfg.Runtime.Docker.Host != config.DefaultDockerHost {
		t.Errorf("Runtime.Docker.Host = %q, want %q",
			cfg.Runtime.Docker.Host, config.DefaultDockerHost)
	}

	if cfg.Discovery.OptInOnly {
		t.Errorf("Discovery.OptInOnly = %v, want %v", cfg.Discovery.OptInOnly, false)
	}

	if len(cfg.Discovery.Include.Names) != 0 {
		t.Errorf("Discovery.Include.Names = %v, want empty", cfg.Discovery.Include.Names)
	}

	if len(cfg.Discovery.Exclude.Names) != 0 {
		t.Errorf("Discovery.Exclude.Names = %v, want empty", cfg.Discovery.Exclude.Names)
	}

	t.Run("restic defaults", func(t *testing.T) {
		t.Parallel()
		assertResticDefaults(t, cfg.Restic)
	})
}

func assertResticDefaults(
	t *testing.T,
	restic config.ResticConfig,
) {
	t.Helper()

	if restic.Binary != config.DefaultResticBinary {
		t.Errorf("Binary = %q, want %q", restic.Binary, config.DefaultResticBinary)
	}

	if restic.Repository != "" {
		t.Errorf("Repository = %q, want %q", restic.Repository, "")
	}

	if restic.Password != "" {
		t.Errorf("Password = %q, want %q", restic.Password, "")
	}

	if restic.PasswordFile != "" {
		t.Errorf("PasswordFile = %q, want %q", restic.PasswordFile, "")
	}

	if len(restic.Environment) != 0 {
		t.Errorf("Environment = %v, want empty", restic.Environment)
	}
}

func TestLoadFromYAMLFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte("logging:\n  level: debug\noutput:\n  format: json\n")

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Logging.Level != config.LogLevelDebug {
		t.Errorf("Logging.Level = %q, want %q", cfg.Logging.Level, config.LogLevelDebug)
	}

	if cfg.Output.Format != string(report.ModeJSON) {
		t.Errorf("Output.Format = %q, want %q", cfg.Output.Format, string(report.ModeJSON))
	}
}

func TestLoadEnvOverride(t *testing.T) {
	t.Setenv("CONBA_LOGGING_LEVEL", config.LogLevelDebug)

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Logging.Level != config.LogLevelDebug {
		t.Errorf("Logging.Level = %q, want %q", cfg.Logging.Level, config.LogLevelDebug)
	}

	if cfg.Output.Format != string(report.ModeText) {
		t.Errorf("Output.Format = %q, want %q", cfg.Output.Format, string(report.ModeText))
	}
}

func TestLoadValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		yaml    string
		wantErr error
	}{
		{
			name:    "invalid level trace",
			yaml:    "logging:\n  level: trace\n",
			wantErr: config.ErrInvalidLogLevel,
		},
		{
			name:    "invalid output format xml",
			yaml:    "output:\n  format: xml\n",
			wantErr: report.ErrInvalidMode,
		},
		{
			name:    "invalid runtime type podman",
			yaml:    "runtime:\n  type: podman\n",
			wantErr: config.ErrInvalidRuntimeType,
		},
		{
			name:    "negative lock timeout",
			yaml:    "restic:\n  lock_timeout: -1s\n",
			wantErr: config.ErrInvalidLockTimeout,
		},
		{
			name:    "negative retention",
			yaml:    "retention:\n  keep_weekly: -1\n",
			wantErr: config.ErrInvalidRetention,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			cfgFile := filepath.Join(dir, "conba.yaml")

			writeErr := os.WriteFile(cfgFile, []byte(test.yaml), 0o600)
			if writeErr != nil {
				t.Fatalf("failed to write temp config: %v", writeErr)
			}

			_, err := config.Load(cfgFile)
			if err == nil {
				t.Fatal("Load() expected error, got nil")
			}

			if !errors.Is(err, test.wantErr) {
				t.Errorf("error = %q, want %v", err.Error(), test.wantErr)
			}
		})
	}
}

func TestLoadValidation_InvalidFilterPatterns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
	}{
		{
			name: "invalid include name pattern",
			yaml: "discovery:\n  include:\n    name_patterns:\n      - \"[\"\n",
		},
		{
			name: "invalid exclude id pattern",
			yaml: "discovery:\n  exclude:\n    id_patterns:\n      - \"[\"\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			cfgFile := filepath.Join(dir, "conba.yaml")

			writeErr := os.WriteFile(cfgFile, []byte(test.yaml), 0o600)
			if writeErr != nil {
				t.Fatalf("failed to write temp config: %v", writeErr)
			}

			_, err := config.Load(cfgFile)
			if err == nil {
				t.Fatal("Load() expected error, got nil")
			}

			if !errors.Is(err, config.ErrInvalidFilterPattern) {
				t.Errorf("error = %q, want %v", err.Error(), config.ErrInvalidFilterPattern)
			}
		})
	}
}

func TestLoadDiscoveryFromYAML(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte(`discovery:
  opt_in_only: true
  include:
    names: ["myapp", "postgres"]
    ids: ["abc123"]
  exclude:
    names: ["redis"]
`)

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if !cfg.Discovery.OptInOnly {
		t.Error("Discovery.OptInOnly = false, want true")
	}

	if !slices.Equal(cfg.Discovery.Include.Names, []string{"myapp", "postgres"}) {
		t.Errorf("Include.Names = %v", cfg.Discovery.Include.Names)
	}

	if !slices.Equal(cfg.Discovery.Include.IDs, []string{"abc123"}) {
		t.Errorf("Include.IDs = %v", cfg.Discovery.Include.IDs)
	}

	if !slices.Equal(cfg.Discovery.Exclude.Names, []string{"redis"}) {
		t.Errorf("Exclude.Names = %v", cfg.Discovery.Exclude.Names)
	}

	if len(cfg.Discovery.Exclude.IDs) != 0 {
		t.Errorf("Exclude.IDs = %v, want empty", cfg.Discovery.Exclude.IDs)
	}
}

func TestLoad_RejectsUnknownKeys(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"logging.format":    "logging:\n  format: json\n",
		"restic.extra_args": "restic:\n  extra_args: [\"--verbose\"]\n",
		"retentoin":         "retentoin:\n  keep_daily: 7\n",
	}

	for key, yaml := range tests {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			cfgFile := filepath.Join(t.TempDir(), "conba.yaml")
			writeFile(t, cfgFile, yaml)

			_, err := config.Load(cfgFile)

			name := key[strings.LastIndex(key, ".")+1:]
			if err == nil || !strings.Contains(err.Error(), "invalid keys: "+name) {
				t.Errorf("Load() error = %v, want it to name %s", err, name)
			}
		})
	}
}

func TestLoadResticFromYAML(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte(`restic:
  binary: /usr/bin/restic
  repository: "/tmp/restic-test-repo"
  password: "secret"
  password_file: "/run/secrets/restic-pw"
  environment:
    RESTIC_CACHE_DIR: "/tmp/restic-cache"
`)

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Restic.Binary != "/usr/bin/restic" {
		t.Errorf("Restic.Binary = %q, want %q", cfg.Restic.Binary, "/usr/bin/restic")
	}

	if cfg.Restic.Repository != "/tmp/restic-test-repo" {
		t.Errorf(
			"Restic.Repository = %q, want %q",
			cfg.Restic.Repository,
			"/tmp/restic-test-repo",
		)
	}

	if cfg.Restic.Password != "secret" {
		t.Errorf("Restic.Password = %q, want %q", cfg.Restic.Password, "secret")
	}

	if cfg.Restic.PasswordFile != "/run/secrets/restic-pw" {
		t.Errorf(
			"Restic.PasswordFile = %q, want %q",
			cfg.Restic.PasswordFile,
			"/run/secrets/restic-pw",
		)
	}

	assertResticEnvironment(t, cfg.Restic.Environment, map[string]string{
		"restic_cache_dir": "/tmp/restic-cache",
	})
}

func assertResticEnvironment(
	t *testing.T,
	got map[string]string,
	want map[string]string,
) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf(
			"Environment has %d entries, want %d",
			len(got),
			len(want),
		)
	}

	for key, wantVal := range want {
		gotVal, ok := got[key]
		if !ok {
			t.Errorf("Environment missing key %q", key)
		}

		if gotVal != wantVal {
			t.Errorf(
				"Environment[%q] = %q, want %q",
				key,
				gotVal,
				wantVal,
			)
		}
	}
}

func TestResticConfigValidate_Valid(t *testing.T) {
	t.Parallel()

	cfg := config.ResticConfig{
		Binary:       "restic",
		Repository:   "/tmp/repo",
		Password:     "secret",
		PasswordFile: "",
		LockTimeout:  0,
		Environment:  nil,
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResticConfigValidate_PasswordFileValid(t *testing.T) {
	t.Parallel()

	cfg := config.ResticConfig{
		Binary:       "restic",
		Repository:   "/tmp/repo",
		Password:     "",
		PasswordFile: "/tmp/passfile",
		LockTimeout:  0,
		Environment:  nil,
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResticConfigValidate_MissingRepository(t *testing.T) {
	t.Parallel()

	cfg := config.ResticConfig{
		Binary:       "restic",
		Repository:   "",
		Password:     "secret",
		PasswordFile: "",
		LockTimeout:  0,
		Environment:  nil,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("want error, got nil")
	}

	if !errors.Is(err, config.ErrMissingRepository) {
		t.Errorf("want ErrMissingRepository, got %v", err)
	}
}

func TestResticConfigValidate_MissingPassword(t *testing.T) {
	t.Parallel()

	cfg := config.ResticConfig{
		Binary:       "restic",
		Repository:   "/tmp/repo",
		Password:     "",
		PasswordFile: "",
		LockTimeout:  0,
		Environment:  nil,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("want error, got nil")
	}

	if !errors.Is(err, config.ErrMissingPassword) {
		t.Errorf("want ErrMissingPassword, got %v", err)
	}
}

func TestRetentionConfig_IsEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  config.RetentionConfig
		want bool
	}{
		{"all zero", retentionFor(0, 0, 0, 0), true},
		{"keep_daily set", retentionFor(7, 0, 0, 0), false},
		{"keep_weekly set", retentionFor(0, 4, 0, 0), false},
		{"keep_monthly set", retentionFor(0, 0, 6, 0), false},
		{"keep_yearly set", retentionFor(0, 0, 0, 1), false},
		{"all set", retentionFor(7, 4, 6, 1), false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := test.cfg.IsEmpty()
			if got != test.want {
				t.Errorf("IsEmpty() = %t, want %t", got, test.want)
			}
		})
	}
}

func retentionFor(daily, weekly, monthly, yearly int) config.RetentionConfig {
	return config.RetentionConfig{
		KeepDaily:   daily,
		KeepWeekly:  weekly,
		KeepMonthly: monthly,
		KeepYearly:  yearly,
	}
}

func TestLoadPreBackupCommands_AbsentDefaultsFalse(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.PreBackupCommands.Enabled {
		t.Errorf(
			"PreBackupCommands.Enabled = %v, want %v",
			cfg.PreBackupCommands.Enabled,
			false,
		)
	}
}

func TestLoadPreBackupCommands_EnabledTrue(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte("pre_backup_commands:\n  enabled: true\n")

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if !cfg.PreBackupCommands.Enabled {
		t.Errorf(
			"PreBackupCommands.Enabled = %v, want %v",
			cfg.PreBackupCommands.Enabled,
			true,
		)
	}
}

func TestLoadPreBackupCommands_EnabledFalse(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte("pre_backup_commands:\n  enabled: false\n")

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.PreBackupCommands.Enabled {
		t.Errorf(
			"PreBackupCommands.Enabled = %v, want %v",
			cfg.PreBackupCommands.Enabled,
			false,
		)
	}
}

func TestLoadPreBackupCommands_InvalidValue(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte("pre_backup_commands:\n  enabled: \"yes\"\n")

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	_, err := config.Load(cfgFile)
	if err == nil {
		t.Fatal("Load() expected error for invalid pre_backup_commands.enabled, got nil")
	}
}

func TestLoadExplicitMissingFile(t *testing.T) {
	t.Parallel()

	_, err := config.Load("/nonexistent/conba.yaml")
	if err == nil {
		t.Fatal("Load() expected error for nonexistent explicit file, got nil")
	}
}

func TestLoad_RetentionFromYAML(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "conba.yaml")
	content := []byte(`retention:
  keep_daily: 7
  keep_weekly: 4
  keep_monthly: 6
  keep_yearly: 2
`)

	writeErr := os.WriteFile(cfgFile, content, 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write temp config: %v", writeErr)
	}

	cfg, err := config.Load(cfgFile)
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Retention.KeepDaily != 7 {
		t.Errorf("Retention.KeepDaily = %d, want %d", cfg.Retention.KeepDaily, 7)
	}

	if cfg.Retention.KeepWeekly != 4 {
		t.Errorf("Retention.KeepWeekly = %d, want %d", cfg.Retention.KeepWeekly, 4)
	}

	if cfg.Retention.KeepMonthly != 6 {
		t.Errorf("Retention.KeepMonthly = %d, want %d", cfg.Retention.KeepMonthly, 6)
	}

	if cfg.Retention.KeepYearly != 2 {
		t.Errorf("Retention.KeepYearly = %d, want %d", cfg.Retention.KeepYearly, 2)
	}
}

func TestLoad_RetentionFromEnv(t *testing.T) {
	t.Setenv("CONBA_RETENTION_KEEP_DAILY", "7")
	t.Setenv("CONBA_RETENTION_KEEP_WEEKLY", "4")
	t.Setenv("CONBA_RETENTION_KEEP_MONTHLY", "6")
	t.Setenv("CONBA_RETENTION_KEEP_YEARLY", "2")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Retention.KeepDaily != 7 {
		t.Errorf("Retention.KeepDaily = %d, want %d", cfg.Retention.KeepDaily, 7)
	}

	if cfg.Retention.KeepWeekly != 4 {
		t.Errorf("Retention.KeepWeekly = %d, want %d", cfg.Retention.KeepWeekly, 4)
	}

	if cfg.Retention.KeepMonthly != 6 {
		t.Errorf("Retention.KeepMonthly = %d, want %d", cfg.Retention.KeepMonthly, 6)
	}

	if cfg.Retention.KeepYearly != 2 {
		t.Errorf("Retention.KeepYearly = %d, want %d", cfg.Retention.KeepYearly, 2)
	}
}

func TestLoad_ResticFromEnv(t *testing.T) {
	t.Setenv("CONBA_RESTIC_REPOSITORY", "/tmp/probe-repo")
	t.Setenv("CONBA_RESTIC_PASSWORD", "probe-password")
	t.Setenv("CONBA_RESTIC_PASSWORD_FILE", "/etc/probe-pwfile")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Restic.Repository != "/tmp/probe-repo" {
		t.Errorf("Restic.Repository = %q, want %q",
			cfg.Restic.Repository, "/tmp/probe-repo")
	}

	if cfg.Restic.Password != "probe-password" {
		t.Errorf("Restic.Password = %q, want %q",
			cfg.Restic.Password, "probe-password")
	}

	if cfg.Restic.PasswordFile != "/etc/probe-pwfile" {
		t.Errorf("Restic.PasswordFile = %q, want %q",
			cfg.Restic.PasswordFile, "/etc/probe-pwfile")
	}
}

func TestLoad_EmptyRetentionDoesNotFail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		yaml string
	}{
		{
			name: "no retention block",
			yaml: "logging:\n  level: info\n",
		},
		{
			name: "empty retention block",
			yaml: "retention: {}\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			cfgFile := filepath.Join(dir, "conba.yaml")

			writeErr := os.WriteFile(cfgFile, []byte(test.yaml), 0o600)
			if writeErr != nil {
				t.Fatalf("failed to write temp config: %v", writeErr)
			}

			cfg, err := config.Load(cfgFile)
			if err != nil {
				t.Fatalf("Load() returned unexpected error: %v", err)
			}

			want := config.RetentionConfig{
				KeepDaily:   0,
				KeepWeekly:  0,
				KeepMonthly: 0,
				KeepYearly:  0,
			}

			if cfg.Retention != want {
				t.Errorf("Retention = %+v, want %+v", cfg.Retention, want)
			}
		})
	}
}

const loggingDebugYAML = "logging:\n  level: debug\n"

func TestLoad_IgnoresWorkingDirectory(t *testing.T) {
	workDir := t.TempDir()
	writeFile(t, filepath.Join(workDir, "conba.yaml"), loggingDebugYAML)
	t.Chdir(workDir)
	t.Setenv("HOME", t.TempDir())

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Logging.Level != config.LogLevelInfo {
		t.Errorf("Logging.Level = %q, want the default, not the value from the working directory",
			cfg.Logging.Level)
	}
}

func TestLoad_FindsConfigInHome(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "conba")

	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		t.Fatalf("create config directory: %v", err)
	}

	writeFile(t, filepath.Join(dir, "conba.yaml"), loggingDebugYAML)
	t.Setenv("HOME", home)

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Logging.Level != config.LogLevelDebug {
		t.Errorf("Logging.Level = %q, want %q", cfg.Logging.Level, config.LogLevelDebug)
	}
}

func TestResticConfigValidate_NamesConfigLocations(t *testing.T) {
	t.Parallel()

	var cfg config.Config

	err := cfg.Restic.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want an error")
	}

	for _, want := range []string{"-c", "$HOME/.config/conba", "/etc/conba"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error = %q, want it to mention %q", err, want)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}
