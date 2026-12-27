package backup

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/runtime"
	"github.com/lazybytez/conba/internal/support/format"
	"github.com/lazybytez/conba/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

const (
	eventStream = "backup.stream"
	eventTarget = "backup.target"
)

// ErrTargetsFailed is returned by Run when one or more backup targets fail.
var ErrTargetsFailed = errors.New("backup targets failed")

// RunError reports how a backup cycle ended, carrying per-outcome counts so
// callers can distinguish a partial failure from a total one. It satisfies
// errors.Is(err, ErrTargetsFailed).
type RunError struct {
	Succeeded int
	Skipped   int
	Failed    int
}

// Error implements error.
func (e *RunError) Error() string {
	total := e.Succeeded + e.Skipped + e.Failed

	return fmt.Sprintf("%d of %d target(s) failed", e.Failed, total)
}

// Is reports that a RunError matches the ErrTargetsFailed sentinel.
func (e *RunError) Is(target error) bool {
	return target == ErrTargetsFailed
}

// Func is the signature for a backup operation on a single path with tags.
type Func func(ctx context.Context, path string, tags []string) (restic.BackupSummary, error)

// Options bundles the dependencies and inputs required by Run.
type Options struct {
	BackupFn         Func
	StreamFn         StreamFunc
	Execer           runtime.CommandExecer
	PreBackupEnabled bool
	Hostname         string
}

// targetOutcome classifies the result of backing up a single target.
type targetOutcome int

const (
	outcomeSucceeded targetOutcome = iota
	outcomeSkipped
	outcomeFailed
)

// counts aggregates per-target outcomes across a backup cycle.
type counts struct {
	succeeded  int
	skipped    int
	failed     int
	bytesAdded uint64
}

func (c *counts) add(o targetOutcome) {
	switch o {
	case outcomeSucceeded:
		c.succeeded++
	case outcomeSkipped:
		c.skipped++
	case outcomeFailed:
		c.failed++
	}
}

// Run executes backups for all targets sequentially, emitting progress and a
// summary through reporter. Targets are grouped by container so that the
// optional pre-backup stream sub-operation runs at most once per labeled
// container per cycle.
//
// When opts.PreBackupEnabled is false, container labels are ignored and every
// target is backed up via opts.BackupFn as a plain volume backup. When true,
// containers carrying the conba.pre-backup.* labels dispatch through
// opts.StreamFn; volume sub-operations for those containers are skipped
// (replace mode) or run alongside the stream (alongside mode).
//
// Returns a *RunError (matchable via errors.Is(err, ErrTargetsFailed)) if any
// target failed, or the context error when ctx is cancelled during the cycle.
func Run(
	ctx context.Context,
	targets []discovery.Target,
	opts Options,
	reporter report.Reporter,
) error {
	if len(targets) == 0 {
		return nil
	}

	totals := counts{succeeded: 0, skipped: 0, failed: 0, bytesAdded: 0}

	for _, group := range discovery.GroupByContainer(targets) {
		runGroup(ctx, group, opts, reporter, &totals)

		if ctx.Err() != nil {
			return fmt.Errorf("backup interrupted: %w", ctx.Err())
		}
	}

	telemetry.RecordTargets(ctx, telemetry.OutcomeSuccess, totals.succeeded)
	telemetry.RecordTargets(ctx, telemetry.OutcomeSkipped, totals.skipped)
	telemetry.RecordTargets(ctx, telemetry.OutcomeFailure, totals.failed)

	reporter.Emit(report.Event{
		Level: report.LevelInfo,
		Name:  "backup.summary",
		Message: fmt.Sprintf(
			"Backup complete: %d succeeded, %d skipped, %d failed, %s added.",
			totals.succeeded, totals.skipped, totals.failed, format.Bytes(totals.bytesAdded),
		),
		Fields: []report.Field{
			report.F("succeeded", totals.succeeded),
			report.F("skipped", totals.skipped),
			report.F("failed", totals.failed),
			report.F("bytes_added", totals.bytesAdded),
		},
	})

	if totals.failed > 0 {
		return &RunError{
			Succeeded: totals.succeeded,
			Skipped:   totals.skipped,
			Failed:    totals.failed,
		}
	}

	return nil
}

// runGroup processes one container's targets, branching on whether the
// container has a pre-backup spec and whether the feature is enabled.
func runGroup(
	ctx context.Context,
	group []discovery.Target,
	opts Options,
	reporter report.Reporter,
	totals *counts,
) {
	if !opts.PreBackupEnabled {
		runVolumeOnly(ctx, group, opts.BackupFn, opts.Hostname, reporter, totals)

		return
	}

	first := group[0]

	spec, hasSpec, err := filter.PreBackup(first)
	if err != nil {
		reporter.Emit(report.Event{
			Level: report.LevelError,
			Style: report.StyleError,
			Name:  eventStream,
			Message: fmt.Sprintf(
				"Failed %s stream: invalid pre-backup labels: %v", first.Container.Name, err,
			),
			Fields: []report.Field{
				report.F("container", first.Container.Name),
				report.F("outcome", "failed"),
				report.F("error", err.Error()),
			},
		})

		totals.add(outcomeFailed)

		return
	}

	if !hasSpec {
		runVolumeOnly(ctx, group, opts.BackupFn, opts.Hostname, reporter, totals)

		return
	}

	runStreamOnce(ctx, spec, first.Container.Name, opts, reporter, totals)
	runVolumesForLabeledGroup(ctx, group, opts.BackupFn, spec, opts.Hostname, reporter, totals)
}

// runVolumeOnly performs a per-target volume backup loop without consulting
// pre-backup labels.
func runVolumeOnly(
	ctx context.Context,
	group []discovery.Target,
	backupFn Func,
	hostname string,
	reporter report.Reporter,
	totals *counts,
) {
	for _, target := range group {
		if ctx.Err() != nil {
			return
		}

		runTarget(ctx, target, backupFn, hostname, reporter, totals)
	}
}

// runStreamOnce dispatches the single stream sub-operation for a labeled
// container and reports its outcome under a synthetic "<container> stream"
// identity.
func runStreamOnce(
	ctx context.Context,
	spec filter.Spec,
	containerName string,
	opts Options,
	reporter report.Reporter,
	totals *counts,
) {
	container := telemetry.KeyContainer.String(containerName)
	spanCtx, endSpan := telemetry.StartSpan(ctx, "backup stream", container)
	summary, err := RunStream(
		spanCtx, spec, containerName, opts.Hostname, opts.Execer, opts.StreamFn)
	endSpan(err)

	if err != nil {
		reporter.Emit(report.Event{
			Level:   report.LevelError,
			Style:   report.StyleError,
			Name:    eventStream,
			Message: fmt.Sprintf("Failed %s stream: %v", containerName, err),
			Fields: []report.Field{
				report.F("container", containerName),
				report.F("outcome", "failed"),
				report.F("error", err.Error()),
			},
		})

		totals.add(outcomeFailed)

		return
	}

	emitSuccess(reporter, eventStream, containerName+" stream", summary,
		report.F("container", containerName))
	telemetry.RecordBackup(ctx, summary.BytesAdded, summary.BytesProcessed, container)

	totals.bytesAdded += summary.BytesAdded
	totals.add(outcomeSucceeded)
}

// runVolumesForLabeledGroup handles the volume side for a group whose
// container carries a pre-backup spec. In replace mode the volume backups
// are skipped; in alongside mode they run regardless of stream outcome.
func runVolumesForLabeledGroup(
	ctx context.Context,
	group []discovery.Target,
	backupFn Func,
	spec filter.Spec,
	hostname string,
	reporter report.Reporter,
	totals *counts,
) {
	if spec.Mode == filter.ModeReplace {
		for _, target := range group {
			reporter.Emit(report.Event{
				Level: report.LevelInfo,
				Name:  eventTarget,
				Message: fmt.Sprintf(
					"Skipped %s/%s: replaced by pre-backup stream",
					target.Container.Name, target.Mount.Name,
				),
				Fields: []report.Field{
					report.F("container", target.Container.Name),
					report.F("volume", target.Mount.Name),
					report.F("outcome", "skipped"),
					report.F("reason", "replaced by pre-backup stream"),
				},
			})

			totals.add(outcomeSkipped)
		}

		return
	}

	runVolumeOnly(ctx, group, backupFn, hostname, reporter, totals)
}

// runTarget backs up a single target and counts the outcome.
func runTarget(
	ctx context.Context,
	target discovery.Target,
	backupFn Func,
	hostname string,
	reporter report.Reporter,
	totals *counts,
) {
	reason := target.Mount.SkipReason()
	if target.Mount.Source == "" {
		reason = "no source path"
	}

	if reason != "" {
		warnSkipped(reporter, target, reason)
		totals.add(outcomeSkipped)

		return
	}

	tags := BuildVolumeTags(target, hostname)

	identity := []attribute.KeyValue{
		telemetry.KeyContainer.String(target.Container.Name),
		telemetry.KeyVolume.String(target.Mount.Name),
	}
	spanCtx, endSpan := telemetry.StartSpan(ctx, "backup volume", identity...)
	summary, err := backupFn(spanCtx, target.Mount.Source, tags)
	endSpan(err)

	if err != nil {
		totals.add(reportTargetError(reporter, target, err))

		return
	}

	emitSuccess(reporter, eventTarget, target.Container.Name+"/"+target.Mount.Name, summary,
		report.F("container", target.Container.Name), report.F("volume", target.Mount.Name))
	telemetry.RecordBackup(ctx, summary.BytesAdded, summary.BytesProcessed, identity...)

	totals.bytesAdded += summary.BytesAdded
	totals.add(outcomeSucceeded)
}

// emitSuccess reports a finished backup of subject. Without a snapshot ID the
// summary is unknown and left out.
func emitSuccess(
	reporter report.Reporter, event, subject string,
	summary restic.BackupSummary, identity ...report.Field,
) {
	message := "Backed up " + subject
	fields := slices.Concat(identity, []report.Field{report.F("outcome", "success")})

	if summary.SnapshotID != "" {
		message += ": " + summary.String()
		fields = append(fields,
			report.F("snapshot", summary.SnapshotID),
			report.F("files", summary.Files),
			report.F("bytes_processed", summary.BytesProcessed),
			report.F("bytes_added", summary.BytesAdded),
			report.F("duration_seconds", summary.Seconds),
		)
	}

	reporter.Emit(report.Event{
		Level: report.LevelInfo, Style: report.StyleSuccess,
		Name: event, Message: message, Fields: fields,
	})
}

// reportTargetError emits the warn (source unreadable) or error (failure)
// event for a failed backupFn call and returns the matching outcome.
func warnSkipped(reporter report.Reporter, target discovery.Target, reason string) {
	reporter.Emit(report.Event{
		Level: report.LevelWarn,
		Style: report.StyleWarning,
		Name:  eventTarget,
		Message: fmt.Sprintf(
			"skipping %s/%s: %s", target.Container.Name, target.Mount.Name, reason,
		),
		Fields: []report.Field{
			report.F("container", target.Container.Name),
			report.F("volume", target.Mount.Name),
			report.F("outcome", "skipped"),
			report.F("reason", reason),
		},
	})
}

func reportTargetError(
	reporter report.Reporter,
	target discovery.Target,
	err error,
) targetOutcome {
	if errors.Is(err, restic.ErrSourceUnreadable) {
		reporter.Emit(report.Event{
			Level: report.LevelWarn,
			Style: report.StyleWarning,
			Name:  eventTarget,
			Message: fmt.Sprintf(
				"skipping %s/%s: source unreadable (%v)",
				target.Container.Name, target.Mount.Destination, err,
			),
			Fields: []report.Field{
				report.F("container", target.Container.Name),
				report.F("volume", target.Mount.Name),
				report.F("outcome", "skipped"),
				report.F("reason", "source unreadable"),
			},
		})

		return outcomeSkipped
	}

	reporter.Emit(report.Event{
		Level:   report.LevelError,
		Style:   report.StyleError,
		Name:    eventTarget,
		Message: fmt.Sprintf("Failed %s/%s: %v", target.Container.Name, target.Mount.Name, err),
		Fields: []report.Field{
			report.F("container", target.Container.Name),
			report.F("volume", target.Mount.Name),
			report.F("outcome", "failed"),
			report.F("error", err.Error()),
		},
	})

	return outcomeFailed
}
