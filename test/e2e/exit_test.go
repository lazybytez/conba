//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExitCode_InvalidConfigIsOne asserts a config/precondition
// error maps to exit code 1.
func TestExitCode_InvalidConfigIsOne(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	writeConfig(t, dir, configOpts{ResticRepoPath: filepath.Join(dir, "repo")})

	cfg := runConfig{Dir: dir, Stdin: nil, Env: []string{"CONBA_OUTPUT_FORMAT=bogus"}}

	res := runConba(t, cfg, "status")
	requireFailure(t, res, "conba status")

	if res.ExitCode != 1 {
		t.Errorf("exit code = %d, want 1 (precondition)", res.ExitCode)
	}
}

// TestExitCode_TotalFailureIsThree asserts a cycle where every
// target fails maps to exit code 3.
func TestExitCode_TotalFailureIsThree(t *testing.T) {
	failingName := uniqueName(t, "conba-e2e-total-fail")

	startPreBackupContainer(t, preBackupContainerOpts{
		Name:       failingName,
		VolumeName: failingName + "-data",
		Labels: map[string]string{
			"conba.pre-backup.command": "exit 1",
		},
	})

	cfg, _ := preBackupSetup(t, []string{"^" + failingName + "$"}, true)

	res := runConba(t, cfg, "backup")
	requireFailure(t, res, "conba backup")

	if res.ExitCode != 3 {
		t.Errorf("exit code = %d, want 3 (total failure)", res.ExitCode)
	}
}

// TestExitCode_FatalFollowsOutputFormat asserts the final error is written to
// stderr in the format of the config or of --output, and stdout stays empty.
func TestExitCode_FatalFollowsOutputFormat(t *testing.T) {
	dir := t.TempDir()

	err := os.WriteFile(
		filepath.Join(dir, conbaConfigFilename), []byte("output:\n  format: json\n"), 0o600,
	)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg := runConfig{Dir: dir, Stdin: nil, Env: nil}

	for _, args := range [][]string{{"status"}, {"status", "-o", "json"}} {
		res := runConba(t, cfg, args...)
		requireEvent(t, res.Stderr, "fatal")

		if res.Stdout != "" {
			t.Errorf("conba %v: stdout = %q, want it empty", args, res.Stdout)
		}
	}

	text := runConba(t, cfg, "status", "-o", "text")
	if !strings.HasPrefix(text.Stderr, "error: ") || text.Stdout != "" {
		t.Errorf("text: stdout = %q, stderr = %q", text.Stdout, text.Stderr)
	}
}

// TestExitCode_FixableByTheUser asserts exit code 1 for mistakes in the
// arguments, the config and the repository setup.
func TestExitCode_FixableByTheUser(t *testing.T) {
	resetFixture(t)

	dir := t.TempDir()
	writePreBackupConfig(t, dir, filepath.Join(dir, "repo"), []string{"^none$"}, false)

	valid := runConfig{Dir: dir, Stdin: nil, Env: nil}
	missing := runConba(t, valid, "verify")
	requireSuccess(t, runConba(t, valid, "init"), "conba init")

	wrongPassword := runConfig{
		Dir: dir, Stdin: nil, Env: append(os.Environ(), "CONBA_RESTIC_PASSWORD=wrong"),
	}

	for name, result := range map[string]runResult{
		"repository missing": missing,
		"unknown command":    runConba(t, valid, "bakcup"),
		"unknown flag":       runConba(t, valid, "backup", "--nope"),
		"missing argument":   runConba(t, valid, "diff", "one"),
		"missing flag":       runConba(t, valid, "restore"),
		"wrong password":     runConba(t, wrongPassword, "verify"),
		"config file absent": runConbaRaw(t, valid, "-c", filepath.Join(dir, "no.yaml"), "status"),
	} {
		if result.ExitCode != 1 {
			t.Errorf("%s: exit code = %d, want 1\nstderr: %s", name, result.ExitCode, result.Stderr)
		}
	}
}
