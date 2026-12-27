package cli

import (
	"fmt"
	"io"
	"slices"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/logging"
	"github.com/lazybytez/conba/internal/report"
	"github.com/spf13/cobra"
)

// NewInspectCommand creates the inspect subcommand that lists all
// discovered containers and volumes with filter results.
func NewInspectCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "inspect",
		Short: "Show containers and volumes that would be backed up",
		RunE:  runInspect,
	}
}

func runInspect(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	cfg := config.FromContext(ctx)
	logger := logging.FromContext(ctx)

	if cfg == nil {
		return errMissingConfig
	}

	runtime, cleanup, err := connectRuntime(ctx, cfg, logger)
	if err != nil {
		return err
	}

	defer cleanup()

	targets, err := discovery.Discover(ctx, runtime)
	if err != nil {
		return fmt.Errorf("discover volumes: %w", err)
	}

	result := filter.Apply(targets, cfg.Discovery)

	reporter := report.FromContext(ctx)
	if reporter.Mode() == report.ModeJSON {
		emitInspect(reporter, result)

		return nil
	}

	return printResultWithFeatureFlag(
		reporter.Out(), result, cfg.PreBackupCommands.Enabled,
	)
}

// emitInspect emits one inspect.target event per included and excluded
// target plus an inspect.summary, for json output.
// excludeSkipped moves the volumes that a backup skips to the excluded ones.
func excludeSkipped(result filter.Result) filter.Result {
	moved := filter.Result{Included: nil, Excluded: slices.Clone(result.Excluded)}

	for _, target := range result.Included {
		reason := target.Mount.SkipReason()
		if reason == "" {
			moved.Included = append(moved.Included, target)
		} else {
			moved.Excluded = append(
				moved.Excluded,
				filter.Exclusion{Target: target, Reason: reason},
			)
		}
	}

	return moved
}

func emitInspect(reporter report.Reporter, result filter.Result) {
	result = excludeSkipped(result)

	for _, target := range result.Included {
		reporter.Emit(report.Event{
			Level: report.LevelInfo,
			Name:  "inspect.target",
			Fields: []report.Field{
				report.F("container", target.Container.Name),
				report.F("volume", target.Mount.Name),
				report.F("destination", target.Mount.Destination),
				report.F("type", target.Mount.Type),
				report.F("included", true),
			},
		})
	}

	for _, excl := range result.Excluded {
		reporter.Emit(report.Event{
			Level: report.LevelInfo,
			Name:  "inspect.target",
			Fields: []report.Field{
				report.F("container", excl.Target.Container.Name),
				report.F("volume", excl.Target.Mount.Name),
				report.F("destination", excl.Target.Mount.Destination),
				report.F("type", excl.Target.Mount.Type),
				report.F("included", false),
				report.F("reason", excl.Reason),
			},
		})
	}

	reporter.Emit(report.Event{
		Level: report.LevelInfo,
		Name:  "inspect.summary",
		Fields: []report.Field{
			report.F("included", len(result.Included)),
			report.F("excluded", len(result.Excluded)),
		},
	})
}

func printResultWithFeatureFlag(
	out io.Writer,
	result filter.Result,
	preBackupEnabled bool,
) error {
	if len(result.Included) == 0 && len(result.Excluded) == 0 {
		_, err := fmt.Fprintln(out, "No containers with volumes found.")
		if err != nil {
			return fmt.Errorf("writing output: %w", err)
		}

		return nil
	}

	if len(result.Included) > 0 {
		err := printIncludedSection(out, result.Included, preBackupEnabled)
		if err != nil {
			return err
		}
	}

	if len(result.Excluded) > 0 {
		err := printExcludedSection(out, result.Excluded)
		if err != nil {
			return err
		}
	}

	return nil
}

func printIncludedSection(
	out io.Writer,
	included []discovery.Target,
	preBackupEnabled bool,
) error {
	_, err := fmt.Fprintf(out, "=== Included ===\n\n")
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return printIncluded(out, included, preBackupEnabled)
}

func printExcludedSection(out io.Writer, excluded []filter.Exclusion) error {
	_, err := fmt.Fprintf(out, "=== Excluded ===\n\n")
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return printExcluded(out, excluded)
}

func printIncluded(
	out io.Writer,
	targets []discovery.Target,
	preBackupEnabled bool,
) error {
	grouped := discovery.GroupByContainer(targets)

	for _, group := range grouped {
		first := group[0]

		_, err := fmt.Fprintf(out, "%s (%s)\n",
			first.Container.Name,
			shortID(first.Container.ID))
		if err != nil {
			return fmt.Errorf("writing output: %w", err)
		}

		for _, target := range group {
			skipped := ""
			if reason := target.Mount.SkipReason(); reason != "" {
				skipped = "\n    skipped: " + reason
			}

			_, err = fmt.Fprintf(out, "  %s  %s → %s%s\n",
				target.Mount.Type,
				target.Mount.Name,
				target.Mount.Destination,
				skipped)
			if err != nil {
				return fmt.Errorf("writing output: %w", err)
			}
		}

		err = printPreBackupDetails(out, first, preBackupEnabled)
		if err != nil {
			return err
		}

		_, err = fmt.Fprintln(out)
		if err != nil {
			return fmt.Errorf("writing output: %w", err)
		}
	}

	return nil
}

// printPreBackupDetails renders the verbose pre-backup subsection for a
// container. It emits nothing when the container carries no pre-backup
// labels, and an "invalid" marker line when the labels fail to parse.
// When preBackupEnabled is false, the section header gets a marker noting
// the feature flag is off so operators understand the labels are dormant.
func printPreBackupDetails(
	out io.Writer,
	target discovery.Target,
	preBackupEnabled bool,
) error {
	spec, hasSpec, err := filter.PreBackup(target)
	if err != nil {
		rawMode := target.Container.Labels[filter.LabelPreBackupMode]

		_, writeErr := fmt.Fprintf(out, "  pre-backup: invalid (mode=%s)\n", rawMode)
		if writeErr != nil {
			return fmt.Errorf("writing output: %w", writeErr)
		}

		return nil
	}

	if !hasSpec {
		return nil
	}

	filename := spec.Filename
	if filename == "" {
		filename = target.Container.Name
	}

	header := "  pre-backup:\n"
	if !preBackupEnabled {
		header = "  pre-backup: (disabled, pre_backup_commands.enabled is false)\n"
	}

	restoreCommand := spec.RestoreCommand
	if restoreCommand == "" {
		restoreCommand = "(unset)"
	}

	_, err = fmt.Fprintf(
		out,
		header+
			"    command:   %s\n"+
			"    mode:      %s\n"+
			"    filename:  %s\n"+
			"    restore-command: %s\n",
		spec.Command,
		spec.Mode,
		filename,
		restoreCommand,
	)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func printExcluded(out io.Writer, exclusions []filter.Exclusion) error {
	for _, excl := range exclusions {
		_, err := fmt.Fprintf(out, "%s (%s)  %s → %s\n  reason: %s\n\n",
			excl.Target.Container.Name,
			shortID(excl.Target.Container.ID),
			excl.Target.Mount.Type,
			excl.Target.Mount.Name,
			excl.Reason)
		if err != nil {
			return fmt.Errorf("writing output: %w", err)
		}
	}

	return nil
}

func shortID(containerID string) string {
	const maxLen = 12
	if len(containerID) <= maxLen {
		return containerID
	}

	return containerID[:maxLen]
}
