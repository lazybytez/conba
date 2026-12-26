//go:build e2e

package e2e_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// decodeEvents parses NDJSON output into a slice of generic event objects.
func decodeEvents(t *testing.T, out string) []map[string]any {
	t.Helper()

	var events []map[string]any

	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		event := map[string]any{}

		err := json.Unmarshal([]byte(line), &event)
		if err != nil {
			t.Fatalf("output line is not JSON (%v): %q", err, line)
		}

		events = append(events, event)
	}

	return events
}

// requireEvent fails the test unless out contains an NDJSON object whose
// "event" field equals name, returning that event.
func requireEvent(t *testing.T, out, name string) map[string]any {
	t.Helper()

	for _, event := range decodeEvents(t, out) {
		if event["event"] == name {
			return event
		}
	}

	t.Fatalf("no %q event in output:\n%s", name, out)

	return nil
}

// TestOutput_JSONMode_EmitsEvents drives the read and write commands with
// --output json and asserts each emits its defined NDJSON events.
func TestOutput_JSONMode_EmitsEvents(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	repoPath := filepath.Join(dir, "repo")

	writeConfig(t, dir, configOpts{ResticRepoPath: repoPath})

	cfg := runConfig{Dir: dir, Stdin: nil, Env: nil}

	initRes := runConba(t, cfg, "init", "--output", "json")
	requireSuccess(t, initRes, "conba init --output json")
	requireEvent(t, initRes.Stdout, "init.done")

	backupRes := runConba(t, cfg, "backup", "--output", "json")
	requireSuccess(t, backupRes, "conba backup --output json")
	requireEvent(t, backupRes.Stdout, "backup.target")
	requireEvent(t, backupRes.Stdout, "backup.summary")

	snapsRes := runConba(t, cfg, "snapshots", "--output", "json")
	requireSuccess(t, snapsRes, "conba snapshots --output json")
	requireEvent(t, snapsRes.Stdout, "snapshot")
	requireEvent(t, snapsRes.Stdout, "snapshots.summary")

	statusRes := runConba(t, cfg, "status", "--output", "json")
	requireSuccess(t, statusRes, "conba status --output json")

	status := requireEvent(t, statusRes.Stdout, "repo.status")
	if status["state"] != "ok" {
		t.Errorf("repo.status state = %v, want ok", status["state"])
	}

	verifyRes := runConba(t, cfg, "verify", "--output", "json")
	requireSuccess(t, verifyRes, "conba verify --output json")
	requireEvent(t, verifyRes.Stdout, "verify.done")
}

// TestOutput_NoSecretInOutput asserts the configured repository password
// never appears in command output, in either render mode.
func TestOutput_NoSecretInOutput(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	repoPath := filepath.Join(dir, "repo")
	cacheDir := filepath.Join(dir, "restic-cache")

	err := os.MkdirAll(cacheDir, 0o700)
	if err != nil {
		t.Fatalf("create restic cache dir: %v", err)
	}

	const (
		passwordSecret = "super-secret-pw-9z8y7x"
		envSecret      = "super-secret-env-4a5b6c"
	)

	// Set a restic.environment value too, so the assertion guards the env
	// surface (e.g. an S3 secret key) as well as the password. PATH and the
	// cache dir are required because a non-empty environment block replaces
	// the inherited process environment for the restic subprocess.
	writeConfig(t, dir, configOpts{
		ResticRepoPath: repoPath,
		ResticPassword: passwordSecret,
		ResticEnvironment: map[string]string{
			"PATH":                  os.Getenv("PATH"),
			"RESTIC_CACHE_DIR":      cacheDir,
			"AWS_SECRET_ACCESS_KEY": envSecret,
		},
	})

	cfg := runConfig{Dir: dir, Stdin: nil, Env: nil}

	invocations := [][]string{
		{"init"},
		{"backup"},
		{"snapshots"},
		{"status"},
		{"verify"},
		{"backup", "--output", "json"},
		{"status", "--output", "json"},
	}

	for _, args := range invocations {
		res := runConba(t, cfg, args...)
		combined := res.Stdout + res.Stderr

		for _, leaked := range []string{passwordSecret, envSecret} {
			if strings.Contains(combined, leaked) {
				t.Errorf("conba %v leaked a secret (%q) in output:\nstdout=%s\nstderr=%s",
					args, leaked, res.Stdout, res.Stderr)
			}
		}
	}
}

// TestOutput_FormatSelection asserts text is the default without a terminal,
// and that the config and the flag select JSON.
func TestOutput_FormatSelection(t *testing.T) {
	configured := t.TempDir()

	err := os.WriteFile(
		filepath.Join(configured, conbaConfigFilename), []byte("output:\n  format: json\n"), 0o600,
	)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	defaults := runConfig{Dir: t.TempDir(), Stdin: nil, Env: nil}

	text := runConba(t, defaults, "version")
	requireSuccess(t, text, "conba version")

	if !strings.HasPrefix(text.Stdout, "conba ") {
		t.Errorf("default output = %q, want text", text.Stdout)
	}

	requireEvent(t, runConba(t, defaults, "version", "-o", "json").Stdout, "version")
	requireEvent(t,
		runConba(t, runConfig{Dir: configured, Stdin: nil, Env: nil}, "version").Stdout, "version")

	for _, command := range []string{"version", "status"} {
		res := runConba(t, defaults, command, "-o", "yaml")
		requireFailure(t, res, "conba "+command+" -o yaml")

		if !strings.Contains(res.Stderr, "invalid output format") {
			t.Errorf("conba %s -o yaml: stderr = %q", command, res.Stderr)
		}
	}
}

// TestOutput_JSONLogSharesKeysWithEvents asserts a log collector can read the
// time, level and message of log lines and events the same way.
func TestOutput_JSONLogSharesKeysWithEvents(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, configOpts{ResticRepoPath: filepath.Join(dir, "repo")})

	env := append(os.Environ(), "CONBA_LOGGING_LEVEL=debug")
	cfg := runConfig{Dir: dir, Stdin: nil, Env: env}

	result := runConba(t, cfg, "init", "-o", "json")
	requireSuccess(t, result, "conba init -o json")

	lines := append(decodeEvents(t, result.Stdout), decodeEvents(t, result.Stderr)...)
	if len(lines) < 2 {
		t.Fatalf("want an event and a log line, got %v", lines)
	}

	for _, line := range lines {
		for _, key := range []string{"time", "level", "message"} {
			if value, ok := line[key].(string); !ok || value == "" {
				t.Errorf("%v has no %s", line, key)
			}
		}
	}
}
