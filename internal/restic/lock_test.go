package restic_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/restic"
	"go.uber.org/zap"
)

const lockTestPassword = "test-password"

// lockedRepo returns a repository with one dump that another restic holds an
// exclusive lock on, and a function that releases the lock.
func lockedRepo(t *testing.T) (string, func()) {
	t.Helper()

	repo := filepath.Join(t.TempDir(), "repo")
	client := lockTestClient(t, repo, 0)

	initErr := client.Init(context.Background())
	_, err := client.BackupFromStdin(
		context.Background(), "a.sql", nil, bytes.NewBufferString("payload"))

	err = errors.Join(initErr, err)
	if err != nil {
		t.Fatalf("prepare repository: %v", err)
	}

	env := append(os.Environ(), "RESTIC_REPOSITORY="+repo, "RESTIC_PASSWORD="+lockTestPassword)

	holder := frozenPrune(t, repo, env)
	for holder == nil {
		holder = frozenPrune(t, repo, env)
	}

	return repo, func() {
		_ = holder.Process.Signal(syscall.SIGCONT)
		_ = holder.Wait()
	}
}

// frozenPrune starts a prune and freezes it as soon as its lock appears. It
// returns nil when the prune was faster and has released the lock again.
func frozenPrune(t *testing.T, repo string, env []string) *exec.Cmd {
	t.Helper()

	holder := exec.CommandContext(t.Context(), "restic", "prune")
	holder.Env = env

	err := holder.Start()
	if err != nil {
		t.Fatalf("start the lock holder: %v", err)
	}

	for !hasLock(t, repo) {
		time.Sleep(time.Millisecond)
	}

	err = holder.Process.Signal(syscall.SIGSTOP)
	if err != nil {
		t.Fatalf("freeze the lock holder: %v", err)
	}

	// The signal takes effect with a delay.
	time.Sleep(50 * time.Millisecond)

	if hasLock(t, repo) {
		return holder
	}

	_ = holder.Process.Signal(syscall.SIGCONT)
	_ = holder.Wait()

	return nil
}

// hasLock reports whether repo has a completely written lock.
func hasLock(t *testing.T, repo string) bool {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(repo, "locks"))
	if err != nil {
		t.Fatalf("read locks: %v", err)
	}

	return slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return !strings.Contains(entry.Name(), "-tmp-")
	})
}

func lockTestClient(t *testing.T, repo string, timeout time.Duration) *restic.Client {
	t.Helper()

	_, err := exec.LookPath("restic")
	if err != nil {
		t.Skipf("restic binary not found in PATH: %v", err)
	}

	client, err := restic.New(testResticConfig(repo, withPassword(lockTestPassword),
		func(cfg *config.ResticConfig) {
			cfg.Binary = config.DefaultResticBinary
			cfg.LockTimeout = timeout
		}), zap.NewNop())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return client
}

func TestClient_WaitsForLockWithoutChangingTheDump(t *testing.T) {
	t.Parallel()

	repo, release := lockedRepo(t)
	time.AfterFunc(time.Second, release)

	var dump bytes.Buffer

	err := lockTestClient(t, repo, time.Minute).
		Dump(context.Background(), "latest", "/a.sql", &dump)
	if err != nil {
		t.Fatalf("Dump() error = %v", err)
	}

	if got := dump.String(); got != "payload" {
		t.Errorf("Dump() wrote %q, want only the payload", got)
	}
}

func TestClient_NoLockTimeoutFailsAtOnce(t *testing.T) {
	t.Parallel()

	repo, release := lockedRepo(t)
	defer release()

	err := lockTestClient(t, repo, 0).Prune(context.Background())
	if !errors.Is(err, restic.ErrRepoLocked) {
		t.Errorf("Prune() error = %v, want ErrRepoLocked", err)
	}
}
