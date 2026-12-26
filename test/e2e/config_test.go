//go:build e2e

package e2e_test

import (
	"os"
	"strings"
	"testing"
)

// TestConfig_IgnoresWorkingDirectory asserts that a conba.yaml in the working
// directory is only read when it is passed with --config.
func TestConfig_IgnoresWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, configOpts{ResticRepoPath: "/nonexistent"})

	cfg := runConfig{
		Dir:   dir,
		Stdin: nil,
		Env:   append(os.Environ(), "HOME="+t.TempDir()),
	}

	res := runConbaRaw(t, cfg, "status")
	if res.ExitCode == 0 || !strings.Contains(res.Stderr, "restic.repository is required") {
		t.Errorf("exit code = %d, stderr = %q, want the missing repository error",
			res.ExitCode, res.Stderr)
	}
}
