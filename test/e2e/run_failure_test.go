//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRun_PartialBackupFailure_StillForgets asserts one broken container does
// not keep retention from being applied to the others.
func TestRun_PartialBackupFailure_StillForgets(t *testing.T) {
	failing := uniqueName(t, "conba-e2e-run-fail")
	healthy := uniqueName(t, "conba-e2e-run-ok")

	for name, command := range map[string]string{failing: "exit 1", healthy: "echo data"} {
		startPreBackupContainer(t, preBackupContainerOpts{
			Name:       name,
			VolumeName: name + "-data",
			Labels: map[string]string{
				"conba.pre-backup.command": command, "conba.retention": "1d",
			},
		})
	}

	cfg, repoPath := preBackupSetup(t, []string{"^(" + failing + "|" + healthy + ")$"}, true)

	for range 2 {
		result := runConba(t, cfg, "--output", "json", "run")
		if result.ExitCode != 2 {
			t.Fatalf("exit code = %d, want 2\n%s%s", result.ExitCode, result.Stdout, result.Stderr)
		}

		summary := requireEvent(t, result.Stdout, "run.summary")
		if summary["backup"] != "partial" || summary["forget"] != "ok" {
			t.Errorf("run.summary = %v", summary)
		}
	}

	if got := len(streamSnapshotsOf(resticSnapshots(t, repoPath))); got != 1 {
		t.Errorf("%d stream snapshots after two runs with 1d retention, want 1", got)
	}
}

// TestRun_TotalBackupFailure_Stops asserts no old snapshot is removed when
// nothing could be backed up.
func TestRun_TotalBackupFailure_Stops(t *testing.T) {
	name := uniqueName(t, "conba-e2e-run-total")

	startPreBackupContainer(t, preBackupContainerOpts{
		Name:       name,
		VolumeName: name + "-data",
		Labels:     map[string]string{"conba.pre-backup.command": "exit 1"},
	})

	cfg, _ := preBackupSetup(t, []string{"^" + name + "$"}, true)

	result := runConba(t, cfg, "run")
	if result.ExitCode != 3 {
		t.Errorf("exit code = %d, want 3", result.ExitCode)
	}

	if strings.Contains(result.Stdout, "==> forget") {
		t.Errorf("forget ran after a total failure: %s", result.Stdout)
	}

	requireStdoutContains(t, result, "Run complete: backup failed, forget skipped.")
}

// TestRun_DryRun_ChangesNothing asserts a dry run neither creates the
// repository nor fails because it is missing.
func TestRun_DryRun_ChangesNothing(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	repoPath := filepath.Join(dir, "repo")

	writeConfig(t, dir, configOpts{
		ResticRepoPath:      repoPath,
		ResticPassword:      "",
		IncludeNames:        nil,
		IncludeNamePatterns: nil,
		ExcludeNames:        nil,
		Retention:           retentionKeepOneDaily,
	})

	cfg := runConfig{Dir: dir, Stdin: nil, Env: nil}

	missing := runConba(t, cfg, "run", "--dry-run")
	requireSuccess(t, missing, "conba run --dry-run without a repository")
	requireStdoutContains(t, missing, "Would initialize the repository.")

	_, err := os.Stat(repoPath)
	if !os.IsNotExist(err) {
		t.Fatalf("dry run created the repository: %v", err)
	}

	requireSuccess(t, runConba(t, cfg, "init"), "conba init")

	existing := runConba(t, cfg, "run", "--dry-run")
	requireSuccess(t, existing, "conba run --dry-run")
	requireStdoutContains(t, existing, "Repository exists.")
	requireStdoutContains(t, existing, "==> forget")

	if snaps := resticSnapshots(t, repoPath); len(snaps) != 0 {
		t.Errorf("dry run created %d snapshot(s)", len(snaps))
	}
}
