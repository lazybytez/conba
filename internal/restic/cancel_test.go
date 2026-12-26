package restic_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/restic"
	"go.uber.org/zap"
)

// TestClient_CancelInterruptsRestic asserts a cancelled context lets restic
// clean up after SIGINT instead of killing it, which would leave a stale lock.
func TestClient_CancelInterruptsRestic(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	cleaned := filepath.Join(dir, "cleaned")
	binary := writeProbeScript(t,
		"trap 'touch "+cleaned+"; exit 130' INT\ntouch "+started+"\nwhile :; do sleep 0.05; done\n")

	client, err := restic.New(testResticConfig("/repo", withPassword("secret"),
		func(cfg *config.ResticConfig) { cfg.Binary = binary }), zap.NewNop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() { done <- client.Unlock(ctx) }()

	waitForFile(t, started)
	cancel()

	select {
	case err = <-done:
		if err == nil {
			t.Error("Unlock() = nil after cancel, want an error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Unlock() did not return after cancel")
	}

	_, err = os.Stat(cleaned)
	if err != nil {
		t.Errorf("restic was not interrupted cleanly: %v", err)
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		_, err := os.Stat(path)
		if err == nil {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("%q did not appear", path)
}
