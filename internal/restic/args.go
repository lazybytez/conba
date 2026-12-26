package restic

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	jsonFlag  = "--json"
	quietFlag = "--quiet"
)

// BuildLockArgs returns the global options that make restic wait up to timeout
// for the lock of another process. They precede the command.
func BuildLockArgs(timeout time.Duration) []string {
	if timeout <= 0 {
		return nil
	}

	return []string{"--retry-lock=" + timeout.String()}
}

// BuildInitArgs returns the argument slice for initialising a restic repository.
func BuildInitArgs() []string {
	return []string{"init"}
}

// BuildCatConfigArgs returns the argument slice for reading the repository
// config, the cheapest way to open a repository.
func BuildCatConfigArgs() []string {
	return []string{"cat", "--no-lock", "config"}
}

// BuildBackupArgs returns the argument slice for backing up the given path
// with optional tags.
func BuildBackupArgs(path string, tags []string) []string {
	args := []string{"backup", quietFlag, jsonFlag}
	args = appendTags(args, tags)

	return append(args, "--", path)
}

// BuildBackupFromStdinArgs returns the argument slice for backing up data
// piped to restic's stdin via --stdin, naming the snapshot after filename
// and applying optional tags.
//
// restic does not spawn the source process: conba attaches the reader as
// the restic subprocess stdin.
func BuildBackupFromStdinArgs(filename string, tags []string) []string {
	args := []string{
		"backup", quietFlag, jsonFlag,
		"--stdin",
		"--stdin-filename=" + filename,
	}
	args = appendTags(args, tags)

	return args
}

// withHost adds host to the arguments of a backup, unless it is empty.
func withHost(args []string, host string) []string {
	if host == "" {
		return args
	}

	return slices.Insert(args, 1, "--host="+host)
}

// BuildSnapshotArgs returns the argument slice for listing snapshots
// with optional tag filtering.
func BuildSnapshotArgs(tags []string) []string {
	args := []string{"snapshots", jsonFlag}
	args = appendTags(args, tags)

	return args
}

// BuildForgetArgs returns the argument slice for a forget operation with
// optional tags and retention policy. Only non-zero policy values produce the
// corresponding --keep-* flag. When opts.Prune is true, --prune is appended so
// restic reclaims disk space; when opts.DryRun is true, --dry-run is appended
// so restic reports what would be forgotten without applying changes.
func BuildForgetArgs(tags []string, policy ForgetPolicy, opts ForgetOptions) []string {
	args := []string{"forget", jsonFlag, "--group-by", "host,paths"}
	args = appendTags(args, tags)
	args = appendKeep(args, "--keep-daily", policy.KeepDaily)
	args = appendKeep(args, "--keep-weekly", policy.KeepWeekly)
	args = appendKeep(args, "--keep-monthly", policy.KeepMonthly)
	args = appendKeep(args, "--keep-yearly", policy.KeepYearly)

	if opts.Prune {
		args = append(args, "--prune")
	}

	if opts.DryRun {
		args = append(args, "--dry-run")
	}

	return args
}

// BuildPruneArgs returns the argument slice for reclaiming unused disk space.
func BuildPruneArgs() []string {
	return []string{"prune"}
}

// BuildRestoreArgs returns the argument slice for restoring snapshotID into
// targetPath. When dryRun is true, --dry-run is appended so restic reports
// what it would restore without writing files.
func BuildRestoreArgs(snapshotID string, targetPath string, dryRun bool) []string {
	args := []string{"restore", snapshotID, "--target", targetPath}
	if dryRun {
		args = append(args, "--dry-run")
	}

	return args
}

// BuildDumpArgs returns the argument slice for dumping a single file from
// snapshotID to stdout. The filename is the path inside the snapshot to dump.
// --quiet keeps restic from writing its own messages into the dump.
func BuildDumpArgs(snapshotID string, filename string) []string {
	return []string{"dump", quietFlag, snapshotID, filename}
}

// BuildUnlockArgs returns the argument slice for unlocking a restic repository.
func BuildUnlockArgs() []string {
	return []string{"unlock"}
}

// BuildCheckArgs returns the argument slice for verifying repository
// integrity. When readData is true, all data blobs are read and verified
// (slow but exhaustive); otherwise only repository structure is checked.
func BuildCheckArgs(readData bool) []string {
	args := []string{"check"}
	if readData {
		args = append(args, "--read-data")
	}

	return args
}

// BuildStatsArgs returns the argument slice for retrieving repository statistics.
func BuildStatsArgs() []string {
	return []string{"stats", jsonFlag}
}

// BuildDiffArgs returns the argument slice for diffing two snapshots.
// Snapshot identifiers may be full IDs, short IDs, or the literal "latest".
// When asJSON is true restic emits one JSON record per change plus a final
// statistics record.
func BuildDiffArgs(snapA, snapB string, asJSON bool) []string {
	if asJSON {
		return []string{"diff", "--json", snapA, snapB}
	}

	return []string{"diff", snapA, snapB}
}

// appendTags joins all tags into a single --tag flag. Restic treats values
// within one --tag (comma-separated) as AND, and repeated --tag flags as OR;
// conba always wants AND semantics for filtering, and backup accepts the
// same comma form as additive tags.
func appendTags(args []string, tags []string) []string {
	if len(tags) == 0 {
		return args
	}

	return append(args, "--tag", strings.Join(tags, ","))
}

func appendKeep(args []string, flag string, value int) []string {
	if value <= 0 {
		return args
	}

	return append(args, flag, strconv.Itoa(value))
}
