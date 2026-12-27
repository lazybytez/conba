package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lazybytez/conba/internal/config"
)

func TestLoad_Hostname(t *testing.T) {
	t.Parallel()

	system, err := os.Hostname()
	if err != nil {
		t.Fatalf("read hostname: %v", err)
	}

	for yaml, want := range map[string]string{
		"":                 system,
		"hostname: web1\n": "web1",
	} {
		cfgFile := filepath.Join(t.TempDir(), "conba.yaml")
		writeFile(t, cfgFile, yaml)

		cfg, err := config.Load(cfgFile)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}

		if cfg.Hostname != want {
			t.Errorf("Load(%q): Hostname = %q, want %q", yaml, cfg.Hostname, want)
		}
	}
}

func TestLoad_RejectsHostnameThatBreaksTags(t *testing.T) {
	t.Parallel()

	cfgFile := filepath.Join(t.TempDir(), "conba.yaml")
	writeFile(t, cfgFile, "hostname: \"web1,container=x\"\n")

	_, err := config.Load(cfgFile)
	if !errors.Is(err, config.ErrInvalidHostname) {
		t.Errorf("Load() error = %v, want ErrInvalidHostname", err)
	}
}
