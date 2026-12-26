package docker_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/runtime/docker"
)

// TestExecExitError_ZeroIsNil proves exit code 0 yields a nil error.
func TestExecExitError_ZeroIsNil(t *testing.T) {
	t.Parallel()

	err := docker.ExecExitError(0, []byte("anything on stderr"))
	if err != nil {
		t.Errorf("want nil error for exit 0, got %v", err)
	}
}

// TestExecExitError_NonZeroIncludesCodeAndTail proves a non-zero exit yields an
// error mentioning both the exit code and the captured stderr tail.
func TestExecExitError_NonZeroIncludesCodeAndTail(t *testing.T) {
	t.Parallel()

	err := docker.ExecExitError(137, []byte("permission denied"))
	if err == nil {
		t.Fatal("want non-nil error for non-zero exit")
	}

	msg := err.Error()
	if !strings.Contains(msg, "137") {
		t.Errorf("want error to contain exit code %q, got %q", "137", msg)
	}

	if !strings.Contains(msg, "permission denied") {
		t.Errorf("want error to contain stderr tail %q, got %q", "permission denied", msg)
	}
}

// TestExecExitError_NonZeroEmptyTail proves a non-zero exit with no captured
// stderr still reports the exit code.
func TestExecExitError_NonZeroEmptyTail(t *testing.T) {
	t.Parallel()

	err := docker.ExecExitError(1, nil)
	if err == nil {
		t.Fatal("want non-nil error for non-zero exit")
	}

	if !strings.Contains(err.Error(), "1") {
		t.Errorf("want error to contain exit code %q, got %q", "1", err.Error())
	}
}

// TestExecExitError_IsSentinel proves callers can match the failure with
// errors.Is against the package sentinel.
func TestExecExitError_IsSentinel(t *testing.T) {
	t.Parallel()

	err := docker.ExecExitError(2, []byte("boom"))
	if !errors.Is(err, docker.ErrExecNonZeroExit) {
		t.Errorf("want errors.Is(err, ErrExecNonZeroExit) to be true, got %v", err)
	}
}
