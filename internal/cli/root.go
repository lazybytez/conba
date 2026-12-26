// Package cli assembles the conba command tree and provides the Main
// entry point called by package main.
package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/logging"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/support/precondition"
	"github.com/spf13/cobra"
)

// rootFlags holds the flags shared by all commands.
type rootFlags struct {
	config  string
	output  string
	noColor bool
}

// NewRootCommand creates the root conba command with all subcommands registered.
func NewRootCommand() *cobra.Command {
	var flags rootFlags

	cmd := &cobra.Command{
		Use:   "conba",
		Short: "A simple restic-based container volume backup tool",
		Long: "Conba automates restic backups for container volumes.\n" +
			"It reads a declarative config and runs backup and restore operations.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return prepare(cmd, flags)
		},
	}

	cmd.PersistentFlags().StringVarP(&flags.config, "config", "c", "", "path to config file")
	cmd.PersistentFlags().StringVarP(&flags.output, "output", "o", "",
		"output format: text or json (default: output.format from the config, or text)")
	cmd.PersistentFlags().BoolVar(&flags.noColor, "no-color", false, "disable colored output")
	cmd.AddCommand(NewVersionCommand())
	cmd.AddCommand(NewInitCommand())
	cmd.AddCommand(NewInspectCommand())
	cmd.AddCommand(NewStatusCommand())
	cmd.AddCommand(NewUnlockCommand())
	cmd.AddCommand(NewBackupCommand())
	cmd.AddCommand(NewSnapshotsCommand())
	cmd.AddCommand(NewForgetCommand())
	cmd.AddCommand(NewRunCommand())
	cmd.AddCommand(NewRestoreCommand())
	cmd.AddCommand(NewDiffCommand())
	cmd.AddCommand(NewVerifyCommand())

	return cmd
}

// prepare loads the config and puts it, the logger and the reporter into the
// context of cmd.
func prepare(cmd *cobra.Command, flags rootFlags) error {
	err := cmd.ValidateRequiredFlags()
	if err != nil {
		return fmt.Errorf("check flags: %w", err)
	}

	cfg, err := config.Load(flags.config)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	mode, err := report.ParseMode(cmp.Or(flags.output, cfg.Output.Format))
	if err != nil {
		return fmt.Errorf("parse --output: %w", err)
	}

	diagnostics := report.NewStream(cmd.ErrOrStderr(), flags.noColor)

	logger, err := logging.New(cfg.Logging.Level, mode == report.ModeJSON, diagnostics.Color)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	out := report.NewStream(cmd.OutOrStdout(), flags.noColor)

	ctx := config.WithConfig(cmd.Context(), cfg)
	ctx = logging.WithLogger(ctx, logger)
	ctx = report.WithReporter(ctx, report.New(mode, out, diagnostics))
	cmd.SetContext(ctx)
	startTelemetry(cmd)

	return nil
}

// execute builds the root command, runs it and returns the command that ran.
// The first SIGINT or SIGTERM cancels its context, the second one kills conba.
func execute() (*cobra.Command, error) {
	//nolint:forbidigo // this is the root context
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	context.AfterFunc(ctx, stop)

	cmd, err := NewRootCommand().ExecuteContextC(ctx)
	finishTelemetry(cmd, err)

	if err == nil {
		return cmd, nil
	}

	err = fmt.Errorf("executing command: %w", err)

	// Until the config is loaded, only the arguments and the config can be wrong.
	if config.FromContext(cmd.Context()) == nil {
		err = precondition.Mark(err)
	}

	return cmd, err
}
