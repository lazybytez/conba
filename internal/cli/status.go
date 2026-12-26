package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/logging"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/support/format"
	"github.com/lazybytez/conba/internal/support/redact"
	"github.com/spf13/cobra"
)

// NewStatusCommand creates the status subcommand that shows
// repository status and statistics.
func NewStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show repository status and statistics",
		RunE:  runStatus,
	}
}

func runStatus(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	cfg := config.FromContext(ctx)
	logger := logging.FromContext(ctx)

	if cfg == nil {
		return errMissingConfig
	}

	// A locked repository is a status of its own, so do not wait for the lock.
	resticCfg := cfg.Restic
	resticCfg.LockTimeout = 0

	client, err := restic.Open(cmd.Context(), resticCfg, logger)
	if err != nil {
		return fmt.Errorf("create restic client: %w", err)
	}

	reporter := report.FromContext(ctx)
	repository := redact.Credentials(cfg.Restic.Repository)

	snapshots, err := client.Snapshots(ctx, nil)
	if err != nil {
		return reportStatusError(reporter, repository, err)
	}

	stats, err := client.Stats(ctx)
	if err != nil {
		return fmt.Errorf("get repository stats: %w", err)
	}

	if reporter.Mode() == report.ModeJSON {
		emitRepoStatus(reporter, repository, "ok",
			report.F("snapshots", len(snapshots)),
			report.F("total_size", stats.TotalSize))
		emitHosts(reporter, summarizeHosts(snapshots))

		return nil
	}

	return printStatus(reporter.Out(), repository, snapshots, stats)
}

// reportStatusError renders a not-initialized or locked repository as a
// repo.status event (json) or the human status block (text), returning nil;
// unrecognized errors are wrapped and returned.
func reportStatusError(reporter report.Reporter, repo string, err error) error {
	if reporter.Mode() != report.ModeJSON {
		return handleStatusError(reporter.Out(), repo, err)
	}

	switch {
	case errors.Is(err, restic.ErrRepoNotInitialized):
		emitRepoStatus(reporter, repo, "not_initialized")
	case errors.Is(err, restic.ErrRepoLocked):
		emitRepoStatus(reporter, repo, "locked")
	default:
		return fmt.Errorf("check repository: %w", err)
	}

	return nil
}

// emitRepoStatus emits a single repo.status event with repository and state
// plus any extra fields.
func emitRepoStatus(reporter report.Reporter, repo, state string, extra ...report.Field) {
	fields := append([]report.Field{
		report.F("repository", repo),
		report.F("state", state),
	}, extra...)

	reporter.Emit(report.Event{Level: report.LevelInfo, Name: "repo.status", Fields: fields})
}

// latestSnapshotTime returns the formatted time of the most recent snapshot,
// or "n/a" when there are none.
func latestSnapshotTime(snapshots []restic.Snapshot) string {
	if len(snapshots) == 0 {
		return "n/a"
	}

	latest := slices.MaxFunc(snapshots, func(a, b restic.Snapshot) int {
		return a.Time.Compare(b.Time)
	})

	return format.Time(latest.Time)
}

func handleStatusError(out io.Writer, repo string, err error) error {
	if errors.Is(err, restic.ErrRepoNotInitialized) {
		return printNotInitialized(out, repo)
	}

	if errors.Is(err, restic.ErrRepoLocked) {
		return printLocked(out, repo)
	}

	return fmt.Errorf("check repository: %w", err)
}

func printNotInitialized(out io.Writer, repo string) error {
	_, err := fmt.Fprintf(out,
		"Repository: %s\nStatus:     not initialized (run 'conba init' to create)\n",
		repo)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func printLocked(out io.Writer, repo string) error {
	_, err := fmt.Fprintf(out,
		"Repository: %s\nStatus:     locked (run 'conba unlock' to remove stale locks)\n",
		repo)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func printStatus(
	out io.Writer,
	repo string,
	snapshots []restic.Snapshot,
	stats restic.RepoStats,
) error {
	_, err := fmt.Fprintf(out,
		"Repository: %s\nStatus:     ready\nSnapshots:  %d\nLatest:     %s\nTotal size: %s\n",
		repo,
		len(snapshots),
		latestSnapshotTime(snapshots),
		format.Bytes(stats.TotalSize),
	)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return printHosts(out, summarizeHosts(snapshots))
}
