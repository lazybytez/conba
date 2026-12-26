package restic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"go.uber.org/zap"
)

// Backup runs a restic backup of the given path with optional tags.
// It pre-flights the source path so missing or unreadable sources are
// reported as ErrSourceUnreadable instead of surfacing as opaque
// restic subprocess failures.
func (c *Client) Backup(ctx context.Context, path string, tags []string) (BackupSummary, error) {
	err := checkBackupSource(path)
	if err != nil {
		return BackupSummary{}, err
	}

	output, err := c.run(ctx, withHost(BuildBackupArgs(path, tags), c.host))
	if err != nil {
		return BackupSummary{}, fmt.Errorf("restic backup: %w", err)
	}

	return c.backupSummary(output), nil
}

// BackupFromStdin runs a restic backup that captures data piped from the
// given reader into a snapshot named after filename, with optional tags.
// conba attaches stdin to the restic subprocess directly; restic does not
// spawn a source process. Restic's stderr flows to the conba logger as
// warnings, matching Backup. A non-zero exit status from restic is wrapped
// as ErrResticFailed.
func (c *Client) BackupFromStdin(
	ctx context.Context, filename string, tags []string, stdin io.Reader,
) (BackupSummary, error) {
	output, err := c.runWithStdin(
		ctx,
		withHost(BuildBackupFromStdinArgs(filename, tags), c.host),
		stdin,
	)
	if err != nil {
		return BackupSummary{}, fmt.Errorf("restic backup-from-stdin: %w", err)
	}

	return c.backupSummary(output), nil
}

// backupSummary returns the summary in output. The snapshot exists at this
// point, so an unknown format only costs the numbers.
func (c *Client) backupSummary(output []byte) BackupSummary {
	summary, err := ParseBackupSummary(output)
	if err != nil {
		c.logger.Warn("backup summary is unreadable", zap.Error(err))
	}

	return summary
}

// checkBackupSource pre-flights the backup source path. It classifies
// fs.ErrNotExist and fs.ErrPermission as ErrSourceUnreadable so the
// caller can skip the target rather than treat it as a hard failure.
// os.Stat (not os.Lstat) follows symlinks, matching the way restic
// itself resolves the source argument.
func checkBackupSource(path string) error {
	_, err := os.Stat(path)
	if err == nil {
		return nil
	}

	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("restic backup: %w: %w", ErrSourceUnreadable, err)
	}

	return fmt.Errorf("restic backup: stat source: %w", err)
}
