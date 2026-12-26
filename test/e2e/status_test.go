//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestStatus_Uninitialized asserts that `conba status` against a missing
// repo exits 0 and prints the friendly "not initialized" line. The CLI
// classifies "repository not initialized" as a reportable status rather
// than an error, so exit 0 is intentional.
func TestStatus_Uninitialized(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	repoPath := filepath.Join(dir, "repo")

	writeConfig(t, dir, configOpts{
		ResticRepoPath:           repoPath,
		ResticPassword:           "",
		IncludeNames:             nil,
		IncludeNamePatterns:      nil,
		ExcludeNames:             nil,
		ResticEnvironment:        nil,
		PreBackupCommandsEnabled: false,
	})

	cfg := runConfig{Dir: dir, Stdin: nil, Env: nil}

	result := runConba(t, cfg, "status")
	requireSuccess(t, result, "conba status")
	requireStdoutContains(t, result, "not initialized (run 'conba init' to create)")
	requireStdoutContains(t, result, repoPath)
}

// TestStatus_Initialized asserts that `conba status` reports the ready
// state against a freshly initialized repo.
func TestStatus_Initialized(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	repoPath := filepath.Join(dir, "repo")

	writeConfig(t, dir, configOpts{
		ResticRepoPath:           repoPath,
		ResticPassword:           "",
		IncludeNames:             nil,
		IncludeNamePatterns:      nil,
		ExcludeNames:             nil,
		ResticEnvironment:        nil,
		PreBackupCommandsEnabled: false,
	})

	cfg := runConfig{Dir: dir, Stdin: nil, Env: nil}

	initResult := runConba(t, cfg, "init")
	requireSuccess(t, initResult, "conba init")

	result := runConba(t, cfg, "status")
	requireSuccess(t, result, "conba status")
	requireStdoutContains(t, result, "Status:     ready")
	requireStdoutContains(t, result, repoPath)
}

// TestStatus_ReportsHosts asserts status names the host of the snapshots and
// when its latest one was taken.
func TestStatus_ReportsHosts(t *testing.T) {
	cfg, _, _ := volumeRestoreSetup(t)

	hostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("read hostname: %v", err)
	}

	result := runConba(t, cfg, "status", "-o", "json")
	requireSuccess(t, result, "conba status -o json")

	host := requireEvent(t, result.Stdout, "repo.host")
	if host["host"] != hostname {
		t.Errorf("host = %v, want %s", host["host"], hostname)
	}

	latest, _ := host["latest"].(string)

	taken, err := time.Parse(time.RFC3339, latest)
	if err != nil || time.Since(taken) > time.Hour {
		t.Errorf("latest = %q (%v), want the time of the backup", latest, err)
	}
}
