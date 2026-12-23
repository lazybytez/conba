package restic_test

import (
	"slices"
	"testing"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/restic"
)

func testResticConfig(repo string, opts ...func(*config.ResticConfig)) config.ResticConfig {
	cfg := config.ResticConfig{
		Binary:       "",
		Repository:   repo,
		Password:     "",
		PasswordFile: "",
		ExtraArgs:    nil,
		Environment:  nil,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	return cfg
}

func withPassword(pw string) func(*config.ResticConfig) {
	return func(cfg *config.ResticConfig) {
		cfg.Password = pw
	}
}

func withPasswordFile(path string) func(*config.ResticConfig) {
	return func(cfg *config.ResticConfig) {
		cfg.PasswordFile = path
	}
}

func withEnvironment(env map[string]string) func(*config.ResticConfig) {
	return func(cfg *config.ResticConfig) {
		cfg.Environment = env
	}
}

func TestBuildEnv_PasswordHandling(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  config.ResticConfig
		want []string
	}{
		{
			name: "password set without password_file",
			cfg:  testResticConfig("/repo", withPassword("secret")),
			want: []string{
				"RESTIC_PASSWORD=secret",
				"RESTIC_REPOSITORY=/repo",
			},
		},
		{
			name: "password_file takes priority",
			cfg: testResticConfig(
				"/repo",
				withPassword("secret"),
				withPasswordFile("/etc/restic/pass"),
			),
			want: []string{
				"RESTIC_PASSWORD_FILE=/etc/restic/pass",
				"RESTIC_REPOSITORY=/repo",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := restic.BuildEnv(test.cfg, nil)
			if !slices.Equal(got, test.want) {
				t.Errorf("BuildEnv() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestBuildEnv_Environment(t *testing.T) {
	t.Parallel()

	cfg := testResticConfig("/repo", withPassword("secret"), withEnvironment(map[string]string{
		"b_custom_var":       "two",
		"a_restic_cache_dir": "/tmp/cache",
	}))

	got := restic.BuildEnv(cfg, nil)
	want := []string{
		"A_RESTIC_CACHE_DIR=/tmp/cache",
		"B_CUSTOM_VAR=two",
		"RESTIC_PASSWORD=secret",
		"RESTIC_REPOSITORY=/repo",
	}

	if !slices.Equal(got, want) {
		t.Errorf("BuildEnv() = %v, want %v", got, want)
	}
}

func TestBuildEnv_EdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  config.ResticConfig
		want []string
	}{
		{
			name: "neither password nor password_file",
			cfg:  testResticConfig("/repo"),
			want: []string{
				"RESTIC_REPOSITORY=/repo",
			},
		},
		{
			name: "empty repository still included",
			cfg:  testResticConfig(""),
			want: []string{
				"RESTIC_REPOSITORY=",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := restic.BuildEnv(test.cfg, nil)
			if !slices.Equal(got, test.want) {
				t.Errorf("BuildEnv() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestBuildEnv_Inherited(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		inherited []string
		want      []string
	}{
		{
			name:      "names restic and its helpers need",
			inherited: []string{"HOME=/root", "PATH=/bin", "TMPDIR=/t", "XDG_CACHE_HOME=/c"},
			want:      []string{"HOME=/root", "PATH=/bin", "TMPDIR=/t", "XDG_CACHE_HOME=/c"},
		},
		{
			name: "backend and network variables",
			inherited: []string{
				"AWS_ACCESS_KEY_ID=a=b",
				"RCLONE_CONFIG=/r",
				"RESTIC_CACHE_DIR=/c",
				"no_proxy=n",
			},
			want: []string{
				"AWS_ACCESS_KEY_ID=a=b",
				"RCLONE_CONFIG=/r",
				"RESTIC_CACHE_DIR=/c",
				"no_proxy=n",
			},
		},
		{
			name:      "unrelated variables are dropped",
			inherited: []string{"MY_SECRET_TOKEN=x", "HOMEBREW=y", "MY_AWS_KEY=z", "CONBA_X=1"},
			want:      nil,
		},
		{
			name: "repository and password only come from the config",
			inherited: []string{
				"RESTIC_REPOSITORY=/other", "RESTIC_REPOSITORY_FILE=/f", "RESTIC_PASSWORD=x",
				"RESTIC_PASSWORD_FILE=/p", "RESTIC_PASSWORD_COMMAND=cat /p",
			},
			want: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			configured := []string{"RESTIC_PASSWORD=from-config", "RESTIC_REPOSITORY=/repo"}
			want := slices.Sorted(slices.Values(slices.Concat(configured, test.want)))

			cfg := testResticConfig("/repo", withPassword("from-config"))

			got := restic.BuildEnv(cfg, test.inherited)
			if !slices.Equal(got, want) {
				t.Errorf("BuildEnv() = %v, want %v", got, want)
			}
		})
	}
}

func TestBuildEnv_ConfiguredEnvironmentBeatsInherited(t *testing.T) {
	t.Parallel()

	cfg := testResticConfig("/repo", withEnvironment(map[string]string{"aws_region": "config"}))

	got := restic.BuildEnv(cfg, []string{"AWS_REGION=process"})
	want := []string{"AWS_REGION=config", "RESTIC_REPOSITORY=/repo"}

	if !slices.Equal(got, want) {
		t.Errorf("BuildEnv() = %v, want %v", got, want)
	}
}
