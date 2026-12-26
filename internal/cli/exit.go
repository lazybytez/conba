package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/forget"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/support/redact"
	"github.com/spf13/cobra"
)

// Process exit codes. They let automation distinguish a misconfiguration
// from a partial backup failure from a total failure.
const (
	exitOK          = 0
	exitUsage       = 1
	exitPartialFail = 2
	exitFatal       = 3
)

// Main runs the conba CLI and returns the process exit code. It is the
// single entry point called by package main.
func Main() int {
	cmd, err := execute()
	if err == nil {
		return exitOK
	}

	reportFatal(cmd.ErrOrStderr(), failureMode(cmd), err)

	return exitCode(err)
}

// reportFatal writes the final error to out: a fatal event in JSON mode, an
// "error:" line otherwise.
func reportFatal(out io.Writer, mode report.Mode, err error) {
	if mode == report.ModeJSON {
		report.New(mode, out, false).Emit(report.Event{
			Level:   report.LevelError,
			Name:    "fatal",
			Message: err.Error(),
			Fields:  []report.Field{report.F("error", err.Error())},
		})

		return
	}

	_, _ = fmt.Fprintf(out, "error: %s\n", redact.Credentials(err.Error()))
}

// failureMode returns the output mode of cmd. When cmd failed before its config
// was loaded, only the flag and the environment decide.
func failureMode(cmd *cobra.Command) report.Mode {
	if config.FromContext(cmd.Context()) != nil {
		return report.FromContext(cmd.Context()).Mode()
	}

	mode, err := report.ParseMode(
		cmp.Or(flagString(cmd.Flags(), "output"), os.Getenv("CONBA_OUTPUT_FORMAT")),
	)
	if err != nil {
		return report.ModeText
	}

	return mode
}

// exitCode maps err to a process exit code: exitUsage for
// config/precondition errors, exitPartialFail when a backup/forget cycle
// had at least one success alongside failures, and exitFatal for a total
// failure, an interrupt by SIGINT or SIGTERM, or any unclassified error.
func exitCode(err error) int {
	var (
		backupErr *backup.RunError
		forgetErr *forget.RunError
	)

	switch {
	case errors.Is(err, context.Canceled):
		return exitFatal
	case errors.As(err, &backupErr):
		return targetsExitCode(backupErr.Succeeded)
	case errors.As(err, &forgetErr):
		return targetsExitCode(forgetErr.Succeeded)
	case isPreconditionError(err):
		return exitUsage
	default:
		return exitFatal
	}
}

func targetsExitCode(succeeded int) int {
	if succeeded > 0 {
		return exitPartialFail
	}

	return exitFatal
}

func isPreconditionError(err error) bool {
	preconditions := []error{
		errMissingConfig,
		config.ErrMissingRepository,
		config.ErrMissingPassword,
		config.ErrInvalidLogLevel,
		report.ErrInvalidMode,
		config.ErrInvalidRuntimeType,
		config.ErrInvalidFilterPattern,
		restic.ErrRepoLocked,
		restic.ErrRepoNotInitialized,
	}

	for _, sentinel := range preconditions {
		if errors.Is(err, sentinel) {
			return true
		}
	}

	return false
}
