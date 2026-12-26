package restic_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/restic"
	"go.uber.org/zap"
)

// failingClient returns a client whose restic prints stderr and exits with code.
func failingClient(t *testing.T, code int, stderr string) *restic.Client {
	t.Helper()

	binary := writeProbeScript(t, fmt.Sprintf("cat >&2 <<'EOF'\n%s\nEOF\nexit %d\n", stderr, code))

	client, err := restic.New(testResticConfig("/repo", withPassword("test-password"),
		func(cfg *config.ResticConfig) { cfg.Binary = binary }), zap.NewNop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return client
}

func TestCommandFailure_Classification(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		code   int
		stderr string
		want   error
	}{
		{"missing repository", 10, "Fatal: x", restic.ErrRepoNotInitialized},
		{"locked", 11, "Fatal: x", restic.ErrRepoLocked},
		{"wrong password", 12, "Fatal: x", restic.ErrWrongPassword},
		{
			"missing repository, old restic", 1,
			"Is there a repository at the following location?", restic.ErrRepoNotInitialized,
		},
		{
			"missing config, old restic", 1,
			"Fatal: unable to open config file: stat", restic.ErrRepoNotInitialized,
		},
		{
			"locked, old restic", 1,
			"unable to create lock in backend: repository is already locked by PID 1",
			restic.ErrRepoLocked,
		},
		{
			"unknown repository format", 1,
			"Fatal: config cannot be loaded: unsupported repository version",
			restic.ErrRepoFormatUnsupported,
		},
		{
			"wrong password, old restic", 1,
			"Fatal: wrong password or no key found", restic.ErrWrongPassword,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := failingClient(t, test.code, test.stderr).Snapshots(context.Background(), nil)
			if !errors.Is(err, test.want) {
				t.Errorf("error = %v, want it to match %v", err, test.want)
			}

			if !errors.Is(err, restic.ErrResticFailed) {
				t.Errorf("error = %v, want it to match ErrResticFailed", err)
			}

			if !strings.Contains(err.Error(), test.stderr) {
				t.Errorf("error = %v, want restic's message kept", err)
			}
		})
	}
}

func TestCommandFailure_UnknownStaysUnclassified(t *testing.T) {
	t.Parallel()

	stderr := "unable to create lock in backend: permission denied"

	_, err := failingClient(t, 1, stderr).Snapshots(context.Background(), nil)
	for _, kind := range []error{
		restic.ErrRepoNotInitialized, restic.ErrRepoLocked,
		restic.ErrWrongPassword, restic.ErrRepoAlreadyInitialized,
	} {
		if errors.Is(err, kind) {
			t.Errorf("error %v matches %v, want no classification", err, kind)
		}
	}
}

func TestInit_AcceptsExistingRepository(t *testing.T) {
	t.Parallel()

	for _, stderr := range []string{
		"Fatal: create repository at /r failed: config file already exists",
		"Fatal: create key in repository at /r failed: already initialized",
	} {
		err := failingClient(t, 1, stderr).Init(context.Background())
		if err != nil {
			t.Errorf("Init() = %v for %q, want nil", err, stderr)
		}
	}
}
