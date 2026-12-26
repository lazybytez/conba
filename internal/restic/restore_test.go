package restic_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/lazybytez/conba/internal/restic"
)

func TestRestore_Success(t *testing.T) {
	t.Parallel()

	repoPath, password := newTestRepo(t)
	client := newTestClient(t, repoPath, password)
	ctx := context.Background()

	err := client.Init(ctx)
	if err != nil {
		t.Fatalf("init repo: %v", err)
	}

	dataDir := t.TempDir()
	createTestFile(t, dataDir, "hello.txt", "hello world")

	_, err = client.Backup(ctx, dataDir, []string{"restore-test"})
	if err != nil {
		t.Fatalf("backup: %v", err)
	}

	snapshots, err := client.Snapshots(ctx, []string{"restore-test"})
	if err != nil {
		t.Fatalf("snapshots: %v", err)
	}

	if len(snapshots) != 1 {
		t.Fatalf("expected 1 snapshot, got %d", len(snapshots))
	}

	target := filepath.Join(t.TempDir(), "restore")

	err = client.Restore(ctx, snapshots[0].ID, dataDir, target, false)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}

	//nolint:gosec // test fixture path; no untrusted input
	got, err := os.ReadFile(filepath.Join(target, "hello.txt"))
	if err != nil {
		t.Fatalf("read restored file: %v", err)
	}

	if string(got) != "hello world" {
		t.Errorf("expected restored content %q, got %q", "hello world", string(got))
	}
}

func TestRestore_NonZeroExit(t *testing.T) {
	t.Parallel()

	repoPath, password := newTestRepo(t)
	client := newTestClient(t, repoPath, password)
	ctx := context.Background()

	err := client.Init(ctx)
	if err != nil {
		t.Fatalf("init repo: %v", err)
	}

	target := filepath.Join(t.TempDir(), "restore")

	err = client.Restore(ctx, "doesnotexist123", "/data", target, false)
	if err == nil {
		t.Fatal("expected error for unknown snapshot id, got nil")
	}

	if !errors.Is(err, restic.ErrResticFailed) {
		t.Errorf("expected error wrapping ErrResticFailed, got %v", err)
	}
}

// backupForRestore backs up source and returns the ID of the snapshot.
func backupForRestore(t *testing.T, source string) (*restic.Client, string) {
	t.Helper()

	repoPath, password := newTestRepo(t)
	client := newTestClient(t, repoPath, password)

	err := client.Init(t.Context())
	if err != nil {
		t.Fatalf("init repo: %v", err)
	}

	summary, err := client.Backup(t.Context(), source, nil)
	if err != nil {
		t.Fatalf("backup: %v", err)
	}

	return client, summary.SnapshotID
}

func TestRestore_SingleFile(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	createTestFile(t, dataDir, "app.conf", "a=1")
	createTestFile(t, dataDir, "other.conf", "b=2")

	source := filepath.Join(dataDir, "app.conf")
	client, snapshotID := backupForRestore(t, source)
	target := filepath.Join(t.TempDir(), "restore")

	err := client.Restore(t.Context(), snapshotID, source, target, false)
	if err != nil {
		t.Fatalf("Restore() error = %v", err)
	}

	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 1 || entries[0].Name() != "app.conf" {
		t.Errorf("target contains %v (%v), want only app.conf", entries, err)
	}
}

func TestRestore_Attributes(t *testing.T) {
	t.Parallel()

	const (
		sourceMode = 0o750
		otherMode  = 0o711
		owner      = 1234
	)

	source := filepath.Join(t.TempDir(), "with:colon", "_data")

	err := errors.Join(os.MkdirAll(source, sourceMode), os.Chown(source, owner, owner))
	if err != nil {
		t.Skipf("only root can change the owner: %v", err)
	}

	createTestFile(t, source, "a", "1")

	client, snapshotID := backupForRestore(t, source)

	fresh := filepath.Join(t.TempDir(), "fresh")
	used := t.TempDir()
	createTestFile(t, used, "existing", "1")

	err = os.Chmod(used, otherMode) //nolint:gosec // a mode that differs from the source
	if err != nil {
		t.Fatalf("chmod: %v", err)
	}

	for target, want := range map[string]struct {
		mode os.FileMode
		uid  uint32
	}{
		fresh: {mode: sourceMode, uid: owner},
		used:  {mode: otherMode, uid: 0},
	} {
		err = client.Restore(t.Context(), snapshotID, source, target, false)
		if err != nil {
			t.Fatalf("Restore() error = %v", err)
		}

		info, err := os.Stat(target)
		if err != nil {
			t.Fatalf("stat target: %v", err)
		}

		stat, _ := info.Sys().(*syscall.Stat_t)
		if info.Mode().Perm() != want.mode || stat.Uid != want.uid {
			t.Errorf("%s has mode %v and owner %d, want %v and %d",
				target, info.Mode().Perm(), stat.Uid, want.mode, want.uid)
		}
	}
}

func TestRestore_PathNotInSnapshot(t *testing.T) {
	t.Parallel()

	source := t.TempDir()
	client, snapshotID := backupForRestore(t, source)
	target := filepath.Join(t.TempDir(), "restore")

	err := client.Restore(t.Context(), snapshotID, "/nowhere", target, false)
	if err == nil {
		t.Error("Restore() of an unknown path: error = nil")
	}
}
