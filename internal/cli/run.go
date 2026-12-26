package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/forget"
	"github.com/lazybytez/conba/internal/logging"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/runtime/docker"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.uber.org/zap"
)

// runFlags holds the CLI-provided flags for the run command.
type runFlags struct {
	dryRun   bool
	allHosts bool
	noForget bool
}

// runRequest bundles the dependencies and inputs shared by the
// run command's phase helpers.
type runRequest struct {
	cmd      *cobra.Command
	cfg      *config.Config
	logger   *zap.Logger
	client   *restic.Client
	reporter report.Reporter
	hostname string
	flags    runFlags
}

// NewRunCommand creates the run subcommand that executes the standard
// backup cycle in sequence: init, backup, forget. It is intended for
// CI/CD environments where a single command is preferable to chaining
// the three phases.
func NewRunCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the standard cycle: init, backup, forget",
		RunE:  runRun,
	}

	cmd.Flags().Bool("dry-run", false,
		"show what would happen without making changes")
	cmd.Flags().Bool("all-hosts", false,
		"forget across all hostnames in the repo (default: current host only)")
	cmd.Flags().Bool("no-forget", false,
		"skip the forget phase (run init and backup only)")

	return cmd
}

func runRun(cmd *cobra.Command, _ []string) error {
	req, err := buildRunRequest(cmd)
	if err != nil {
		return err
	}

	repoExists, err := runInitPhase(req)
	if err != nil {
		return err
	}

	targets, runtimeClient, cleanup, err := discoverFiltered(req.cmd.Context(), req.cfg, req.logger)
	if err != nil {
		return err
	}

	// Keep the docker client open across the whole cycle: runBackupPhase wires
	// it as the Execer so backup.Run can run pre-backup commands via the SDK.
	defer cleanup()

	if len(targets) == 0 {
		req.reporter.Emit(report.Event{
			Level:   report.LevelInfo,
			Name:    "run.summary",
			Message: "No volumes discovered; nothing to back up or forget.",
			Fields: []report.Field{
				report.F("backup", phaseSkipped),
				report.F("forget", phaseSkipped),
				report.F("dry_run", req.flags.dryRun),
			},
		})

		return nil
	}

	return runCycle(req, runtimeClient, targets, repoExists)
}

// runCycle runs the backup and the forget phase. A partly failed backup does not
// stop forget, which would otherwise never run while one target is broken.
func runCycle(
	req *runRequest, runtimeClient *docker.Client, targets []discovery.Target, repoExists bool,
) error {
	backupErr := runBackupPhase(req, runtimeClient, targets)
	backupState := phaseState(backupErr)

	if req.flags.noForget || !repoExists || backupState == phaseFailed {
		emitRunSummary(req, backupState, phaseSkipped)

		return backupErr
	}

	forgetErr := runForgetPhase(req, targets)
	emitRunSummary(req, backupState, phaseState(forgetErr))

	if backupErr != nil && forgetErr != nil {
		return fmt.Errorf("%w, %w", backupErr, forgetErr)
	}

	return errors.Join(backupErr, forgetErr)
}

// Phase outcomes reported by the run.summary event.
const (
	phaseOK      = "ok"
	phasePartial = "partial"
	phaseFailed  = "failed"
	phaseSkipped = "skipped"
)

func phaseState(err error) string {
	switch {
	case err == nil:
		return phaseOK
	case exitCode(err) == exitPartialFail:
		return phasePartial
	default:
		return phaseFailed
	}
}

func emitRunSummary(req *runRequest, backupState, forgetState string) {
	level, style := report.LevelInfo, report.StyleSuccess
	if backupState != phaseOK || forgetState == phasePartial || forgetState == phaseFailed {
		level, style = report.LevelError, report.StyleError
	}

	req.reporter.Emit(report.Event{
		Level:   level,
		Style:   style,
		Name:    "run.summary",
		Message: fmt.Sprintf("Run complete: backup %s, forget %s.", backupState, forgetState),
		Fields: []report.Field{
			report.F("backup", backupState),
			report.F("forget", forgetState),
			report.F("dry_run", req.flags.dryRun),
		},
	})
}

func buildRunRequest(cmd *cobra.Command) (*runRequest, error) {
	ctx := cmd.Context()
	cfg := config.FromContext(ctx)
	logger := logging.FromContext(ctx)

	if cfg == nil {
		return nil, errMissingConfig
	}

	flags := readRunFlags(cmd.Flags())

	client, err := restic.Open(cmd.Context(), cfg.Restic, logger)
	if err != nil {
		return nil, fmt.Errorf("create restic client: %w", err)
	}

	hostname, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("get hostname: %w", err)
	}

	return &runRequest{
		cmd:      cmd,
		cfg:      cfg,
		logger:   logger,
		client:   client,
		reporter: report.FromContext(ctx),
		hostname: hostname,
		flags:    flags,
	}, nil
}

func readRunFlags(flags *pflag.FlagSet) runFlags {
	return runFlags{
		dryRun:   flagBool(flags, "dry-run"),
		allHosts: flagBool(flags, "all-hosts"),
		noForget: flagBool(flags, "no-forget"),
	}
}

// runInitPhase initializes the repository. In a dry run it only looks whether the
// repository exists. It returns whether there is one afterwards.
func runInitPhase(req *runRequest) (bool, error) {
	emitPhaseHeader(req.reporter, "init")

	if req.flags.dryRun {
		return runInitDryRun(req)
	}

	err := req.client.Init(req.cmd.Context())
	if err != nil {
		return false, fmt.Errorf("run init: %w", err)
	}

	req.reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Style:   report.StyleSuccess,
		Name:    "init.done",
		Message: "Repository initialized.",
	})

	return true, nil
}

func runInitDryRun(req *runRequest) (bool, error) {
	exists, err := req.client.Exists(req.cmd.Context())
	if err != nil {
		return false, fmt.Errorf("run init: %w", err)
	}

	message := "Would initialize the repository."
	if exists {
		message = "Repository exists."
	}

	req.reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Name:    "init.plan",
		Message: message,
		Fields:  []report.Field{report.F("repository_exists", exists)},
	})

	return exists, nil
}

func runBackupPhase(
	req *runRequest,
	runtimeClient *docker.Client,
	targets []discovery.Target,
) error {
	emitPhaseHeader(req.reporter, "backup")

	if req.flags.dryRun {
		return runBackupDryRun(req.reporter, targets, req.cfg.PreBackupCommands.Enabled)
	}

	opts := buildBackupOptions(req.client, runtimeClient, req.cfg, req.hostname)

	err := backup.Run(req.cmd.Context(), targets, opts, req.reporter)
	if err != nil {
		return fmt.Errorf("run backup: %w", err)
	}

	return nil
}

func runForgetPhase(req *runRequest, targets []discovery.Target) error {
	emitPhaseHeader(req.reporter, "forget")

	opts := buildForgetOptions(
		req.cfg,
		req.hostname,
		req.flags.allHosts,
		req.flags.dryRun,
		req.client.Prune,
	)

	err := forget.Run(
		req.cmd.Context(), targets, req.client.Forget, req.cfg.Retention, opts, req.reporter,
	)
	if err != nil {
		return fmt.Errorf("run forget: %w", err)
	}

	return nil
}

func emitPhaseHeader(reporter report.Reporter, phase string) {
	reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Name:    "run.phase",
		Message: "==> " + phase,
		Fields:  []report.Field{report.F("phase", phase)},
	})
}
