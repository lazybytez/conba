package restic_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/support/precondition"
	"go.uber.org/zap"
)

func openWithBinary(t *testing.T, binary string) error {
	t.Helper()

	_, err := restic.Open(context.Background(), testResticConfig("/repo", withPassword("x"),
		func(cfg *config.ResticConfig) { cfg.Binary = binary }), zap.NewNop())
	if err != nil {
		return fmt.Errorf("open restic: %w", err)
	}

	return nil
}

func TestOpen_ChecksVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		script string
		want   error
	}{
		{"minimum", "echo restic 0.17.0 compiled with go1", nil},
		{"newer minor", "echo restic 0.21.0 compiled with go1", nil},
		{"newer major", "echo restic 1.0.0 compiled with go1", nil},
		{"too old", "echo restic 0.16.5 compiled with go1", restic.ErrResticTooOld},
		{"unreadable version", "echo my wrapper", nil},
		{"finds programs through PATH", "test -n \"$PATH\" && echo restic 0.18.1", nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := openWithBinary(t, writeProbeScript(t, test.script+"\n"))
			if !errors.Is(err, test.want) {
				t.Errorf("Open() error = %v, want %v", err, test.want)
			}

			if err != nil && !precondition.Matches(err) {
				t.Errorf("Open() error = %v, want it marked as fixable by the user", err)
			}
		})
	}
}

func TestOpen_MissingBinary(t *testing.T) {
	t.Parallel()

	for _, binary := range []string{"/nonexistent/restic", "restic-that-does-not-exist"} {
		err := openWithBinary(t, binary)
		if !errors.Is(err, restic.ErrResticNotFound) {
			t.Errorf("Open() with %s: error = %v, want ErrResticNotFound", binary, err)
		}
	}
}
