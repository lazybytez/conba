package cli

import (
	"io"

	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// PrintResult is a test-only wrapper around printResultWithFeatureFlag
// that renders as if the pre-backup feature were enabled.
func PrintResult(out io.Writer, result filter.Result) error {
	return printResultWithFeatureFlag(out, result, true)
}

// Exported aliases for unexported functions, used by tests in cli_test package.
var (
	ShortID                    = shortID
	GroupByContainer           = groupByContainer
	PrintResultWithFeatureFlag = printResultWithFeatureFlag
	PrintExcluded              = printExcluded

	PrintStatus         = printStatus
	PrintNotInitialized = printNotInitialized
	PrintLocked         = printLocked
	HandleStatusError   = handleStatusError

	PrintDryRun = printDryRun

	ExitCode    = exitCode
	EmitVersion = emitVersion

	PrintPreBackupSummary = printPreBackupSummary

	PrintSnapshots      = printSnapshots
	ExtractTag          = extractTag
	BuildFilterTags     = buildFilterTags
	ReadSnapshotFilters = readSnapshotFilters
)

// VersionProbeBinary returns the restic binary the version command probes and
// the config error it warns about.
func VersionProbeBinary(cmd *cobra.Command) (string, error) {
	settings, err := loadVersionSettings(cmd)

	return settings.binary, err
}

// SnapshotFilters exposes the unexported snapshotFilters struct for tests.
type SnapshotFilters = snapshotFilters

// SnapshotFiltersTags exposes snapshotFilters.tags() for tests.
func SnapshotFiltersTags(f SnapshotFilters) []string { return f.tags() }

// Ensure function signatures stay in sync with aliases.
var (
	_ func(string) string                           = shortID
	_ func([]discovery.Target) [][]discovery.Target = groupByContainer
	_ func(io.Writer, filter.Result, bool) error    = printResultWithFeatureFlag
	_ func(io.Writer, []filter.Exclusion) error     = printExcluded

	_ func(io.Writer, string, []restic.Snapshot, restic.RepoStats) error = printStatus
	_ func(io.Writer, string) error                                      = printNotInitialized
	_ func(io.Writer, string) error                                      = printLocked
	_ func(io.Writer, string, error) error                               = handleStatusError

	_ func(io.Writer, []discovery.Target, bool) error = printDryRun
	_ func(io.Writer, []discovery.Target) error       = printPreBackupSummary

	_ func(io.Writer, []restic.Snapshot) error = printSnapshots
	_ func([]string, string) string            = extractTag
	_ func(string, string, string) []string    = buildFilterTags
	_ func(*pflag.FlagSet) snapshotFilters     = readSnapshotFilters
)
