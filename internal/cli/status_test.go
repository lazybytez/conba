package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lazybytez/conba/internal/cli"
	"github.com/lazybytez/conba/internal/restic"
)

var errStatusStub = errors.New("stub: status error")

func TestNewStatusCommand_Use(t *testing.T) {
	t.Parallel()

	cmd := cli.NewStatusCommand()

	if cmd.Use != "status" {
		t.Errorf("Use = %q, want %q", cmd.Use, "status")
	}
}

func TestNewStatusCommand_Short(t *testing.T) {
	t.Parallel()

	cmd := cli.NewStatusCommand()

	if cmd.Short == "" {
		t.Error("Short should not be empty")
	}
}

func TestPrintStatus_Ready(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	snapshots := []restic.Snapshot{
		{
			ID:       "abc123",
			ShortID:  "abc123",
			Time:     time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC),
			Paths:    []string{"/data"},
			Tags:     []string{"daily"},
			Hostname: "host1",
		},
	}
	stats := restic.RepoStats{
		TotalSize:      5 * 1024 * 1024,
		TotalFileCount: 42,
	}

	err := cli.PrintStatus(&buf, "/repo/path", snapshots, stats)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "Repository:") {
		t.Error("output should contain Repository:")
	}

	if !strings.Contains(output, "Status:     ready") {
		t.Error("output should contain Status:     ready")
	}

	if !strings.Contains(output, "Snapshots:") {
		t.Error("output should contain Snapshots:")
	}

	if !strings.Contains(output, "Total size:") {
		t.Error("output should contain Total size:")
	}
}

func TestPrintStatus_NoSnapshots(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	stats := restic.RepoStats{
		TotalSize:      0,
		TotalFileCount: 0,
	}

	err := cli.PrintStatus(&buf, "/repo/path", nil, stats)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "n/a") {
		t.Errorf("output should contain n/a for latest snapshot, got %q", output)
	}
}

func TestPrintNotInitialized(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := cli.PrintNotInitialized(&buf, "/repo/path")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "not initialized") {
		t.Error("output should contain 'not initialized'")
	}

	if !strings.Contains(output, "conba init") {
		t.Error("output should contain 'conba init'")
	}
}

func TestHandleStatusError_NotInitialized(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := cli.HandleStatusError(&buf, "/repo/path",
		fmt.Errorf("snapshots: %w", restic.ErrRepoNotInitialized))
	if err != nil {
		t.Fatalf("want nil, got %v", err)
	}

	if !strings.Contains(buf.String(), "not initialized") {
		t.Error("output should contain 'not initialized'")
	}
}

func TestHandleStatusError_Locked(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := cli.HandleStatusError(&buf, "/repo/path",
		fmt.Errorf("snapshots: %w", restic.ErrRepoLocked))
	if err != nil {
		t.Fatalf("want nil, got %v", err)
	}

	if !strings.Contains(buf.String(), "locked") {
		t.Error("output should contain 'locked'")
	}
}

func TestHandleStatusError_Unknown(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := cli.HandleStatusError(&buf, "/repo/path",
		fmt.Errorf("some unexpected error: %w", errStatusStub))
	if err == nil {
		t.Fatal("want error, got nil")
	}

	if !strings.Contains(err.Error(), "check repository") {
		t.Errorf("error should contain 'check repository', got %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("no output expected for unknown errors, got %q", buf.String())
	}
}

func TestPrintLocked(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := cli.PrintLocked(&buf, "/repo/path")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "locked") {
		t.Error("output should contain 'locked'")
	}

	if !strings.Contains(output, "conba unlock") {
		t.Error("output should contain 'conba unlock'")
	}
}

func TestPrintStatus_LatestIsByTime(t *testing.T) {
	t.Parallel()

	newest := time.Date(2025, time.March, 1, 12, 0, 0, 0, time.UTC)
	snapshots := []restic.Snapshot{
		{ID: "b", ShortID: "b", Time: newest, Paths: nil, Tags: nil, Hostname: ""},
		{
			ID:       "a",
			ShortID:  "a",
			Time:     newest.AddDate(0, -1, 0),
			Paths:    nil,
			Tags:     nil,
			Hostname: "",
		},
	}

	var buf bytes.Buffer

	err := cli.PrintStatus(
		&buf,
		"/repo",
		snapshots,
		restic.RepoStats{TotalSize: 0, TotalFileCount: 0},
	)
	if err != nil {
		t.Fatalf("PrintStatus() error = %v", err)
	}

	if !strings.Contains(buf.String(), "2025-03-01") {
		t.Errorf("status does not show the newest snapshot: %q", buf.String())
	}
}

func hostSnapshot(host string, day int, tags ...string) restic.Snapshot {
	return restic.Snapshot{
		ID: "id", ShortID: "id", Time: time.Date(2026, 4, day, 12, 0, 0, 0, time.UTC),
		Paths: nil, Tags: tags, Hostname: host,
	}
}

func TestPrintStatus_ListsHosts(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := cli.PrintStatus(&buf, "/repo", []restic.Snapshot{
		hostSnapshot("web2", 3),
		hostSnapshot("random-container-id", 9, "hostname=web1"),
		hostSnapshot("web1", 8),
	}, restic.RepoStats{TotalSize: 0, TotalFileCount: 0})
	if err != nil {
		t.Fatalf("PrintStatus() error = %v", err)
	}

	_, table, found := strings.Cut(buf.String(), "\n\n")
	if !found {
		t.Fatalf("no host table in %q", buf.String())
	}

	want := "HOST  SNAPSHOTS  LATEST\n" +
		"web1  2          2026-04-09 12:00:00 UTC\n" +
		"web2  1          2026-04-03 12:00:00 UTC\n"
	if table != want {
		t.Errorf("host table = %q, want %q", table, want)
	}
}
