package cli

import (
	"fmt"

	"github.com/lazybytez/conba/internal/build"
	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/report"
	"github.com/spf13/cobra"
)

// NewVersionCommand creates the version subcommand.
func NewVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			return nil
		},
		RunE: runVersion,
	}
}

func runVersion(cmd *cobra.Command, _ []string) error {
	mode, err := versionOutputMode(cmd)
	if err != nil {
		return err
	}

	reporter := report.New(mode, cmd.OutOrStdout(), false)
	reporter.Emit(report.Event{
		Level: report.LevelInfo,
		Name:  "version",
		Message: fmt.Sprintf(
			"conba %s (go: %s, restic: %s)",
			build.ComputeVersionString(), build.GoVersion(), build.ResticVersion,
		),
		Fields: []report.Field{
			report.F("version", build.ComputeVersionString()),
			report.F("go", build.GoVersion()),
			report.F("restic", build.ResticVersion),
		},
	})

	return nil
}

// versionOutputMode returns the output mode of the version command. It works
// without a valid config, so config errors are ignored.
func versionOutputMode(cmd *cobra.Command) (report.Mode, error) {
	format := flagString(cmd.Flags(), "output")

	if format == "" {
		cfg, err := config.Load(flagString(cmd.Flags(), "config"))
		if err == nil {
			format = cfg.Output.Format
		}
	}

	mode, err := report.ParseMode(format)
	if err != nil {
		return "", fmt.Errorf("parse --output: %w", err)
	}

	return mode, nil
}
