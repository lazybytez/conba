package forget

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
)

// Func is the signature for a forget operation on a tag set with a
// policy and options. Mirrors restic.Client.Forget so tests can inject
// a stub.
type Func func(
	ctx context.Context,
	tags []string,
	policy restic.ForgetPolicy,
	opts restic.ForgetOptions,
) (restic.ForgetSummary, error)

// Options bundles the per-run flags that don't belong in the per-target
// loop.
type Options struct {
	Hostname string
	AllHosts bool
	DryRun   bool
	// Prune reclaims disk space once, after all targets. Nil skips it.
	Prune func(ctx context.Context) error
	// Streams also applies retention to the snapshots of pre-backup commands.
	Streams bool
}

// ErrTargetsFailed is returned by Run when at least one target failed
// (parse error or restic error). Mirrors backup.ErrTargetsFailed.
var ErrTargetsFailed = errors.New("forget targets failed")

// RunError reports how a forget cycle ended, carrying per-outcome counts so
// callers can distinguish a partial failure from a total one. It satisfies
// errors.Is(err, ErrTargetsFailed). Prune is the error of the final prune, if any.
type RunError struct {
	Succeeded int
	Skipped   int
	Failed    int
	Prune     error
}

// Error implements error.
func (e *RunError) Error() string {
	total := e.Succeeded + e.Skipped + e.Failed

	message := fmt.Sprintf("%d of %d target(s) failed", e.Failed, total)
	if e.Prune == nil {
		return message
	}

	if e.Failed == 0 {
		return fmt.Sprintf("prune: %v", e.Prune)
	}

	return fmt.Sprintf("%s, prune: %v", message, e.Prune)
}

// Unwrap returns the error of the final prune.
func (e *RunError) Unwrap() error {
	return e.Prune
}

// Is reports that a RunError matches the ErrTargetsFailed sentinel.
func (e *RunError) Is(target error) bool {
	return target == ErrTargetsFailed
}

// targetOutcome classifies the result of forgetting on a single target.
type targetOutcome int

const (
	outcomeSucceeded targetOutcome = iota
	outcomeSkipped
	outcomeFailed
)

func (e *RunError) add(outcome targetOutcome) {
	switch outcome {
	case outcomeSucceeded:
		e.Succeeded++
	case outcomeSkipped:
		e.Skipped++
	case outcomeFailed:
		e.Failed++
	}
}

// Run iterates targets, resolves effective retention per target, and
// calls forgetFn once per target, and once for the stream snapshots of a
// container if opts.Streams is set, with the target's tags (plus host
// scoping unless opts.AllHosts), emitting progress and a summary through
// reporter. Outcomes split into succeeded / skipped / failed buckets.
func Run(
	ctx context.Context,
	targets []discovery.Target,
	forgetFn Func,
	globalRetention config.RetentionConfig,
	opts Options,
	reporter report.Reporter,
) error {
	if len(targets) == 0 {
		return nil
	}

	result := &RunError{Succeeded: 0, Skipped: 0, Failed: 0, Prune: nil}

	for _, scope := range buildScopes(targets, opts) {
		if scope.firstOfContainer {
			warnEmptyLabel(scope.target, reporter)
		}

		result.add(runScope(ctx, scope, forgetFn, globalRetention, opts, reporter))

		if ctx.Err() != nil {
			return fmt.Errorf("forget interrupted: %w", ctx.Err())
		}
	}

	emitSummary(reporter, opts.DryRun, result.Succeeded, result.Skipped, result.Failed)

	if opts.Prune != nil && !opts.DryRun && result.Succeeded > 0 {
		result.Prune = runPrune(ctx, opts.Prune, reporter)
	}

	if result.Failed > 0 || result.Prune != nil {
		return result
	}

	return nil
}

func runPrune(
	ctx context.Context, prune func(context.Context) error, reporter report.Reporter,
) error {
	err := prune(ctx)
	if err != nil {
		reporter.Emit(report.Event{
			Level:   report.LevelError,
			Style:   report.StyleError,
			Name:    "forget.prune",
			Message: fmt.Sprintf("Failed prune: %v", err),
			Fields: []report.Field{
				report.F("outcome", "failed"), report.F("error", err.Error()),
			},
		})

		return err
	}

	reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Style:   report.StyleSuccess,
		Name:    "forget.prune",
		Message: "Pruned the repository.",
		Fields:  []report.Field{report.F("outcome", "success")},
	})

	return nil
}

func runScope(
	ctx context.Context,
	scope scope,
	forgetFn Func,
	globalRetention config.RetentionConfig,
	opts Options,
	reporter report.Reporter,
) targetOutcome {
	policy, source, err := Resolve(scope.target, globalRetention)
	if err != nil {
		raw := scope.target.Container.Labels[filter.LabelRetention]
		reporter.Emit(report.Event{
			Level: report.LevelError,
			Style: report.StyleError,
			Name:  scope.event(),
			Message: fmt.Sprintf(
				"Failed %s: invalid retention label %q: %v",
				scope.name(), raw, err,
			),
			Fields: scope.fields(
				report.F("outcome", "failed"),
				report.F("error", err.Error()),
			),
		})

		return outcomeFailed
	}

	if source == ResolutionNone {
		reporter.Emit(report.Event{
			Level: report.LevelInfo,
			Name:  scope.event(),
			Message: fmt.Sprintf(
				"Skipped %s: no retention policy configured (label empty, global empty)",
				scope.name(),
			),
			Fields: scope.fields(
				report.F("outcome", "skipped"),
				report.F("reason", "no retention policy configured"),
			),
		})

		return outcomeSkipped
	}

	return applyForget(ctx, scope, forgetFn, policy, opts, reporter)
}

// applyForget runs forgetFn for a scope with a resolved policy and reports
// the outcome.
func applyForget(
	ctx context.Context,
	scope scope,
	forgetFn Func,
	policy config.RetentionConfig,
	opts Options,
	reporter report.Reporter,
) targetOutcome {
	resticOpts := restic.ForgetOptions{Prune: false, DryRun: opts.DryRun}

	summary, err := forgetFn(ctx, scope.tags, ToResticPolicy(policy), resticOpts)
	if err != nil {
		reporter.Emit(report.Event{
			Level:   report.LevelError,
			Style:   report.StyleError,
			Name:    scope.event(),
			Message: fmt.Sprintf("Failed %s: %v", scope.name(), err),
			Fields: scope.fields(
				report.F("outcome", "failed"),
				report.F("error", err.Error()),
			),
		})

		return outcomeFailed
	}

	reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Style:   report.StyleSuccess,
		Name:    scope.event(),
		Message: Describe(summary, opts.DryRun) + " of " + scope.name(),
		Fields: scope.fields(
			report.F("outcome", "success"),
			report.F("removed", summary.Removed),
			report.F("kept", summary.Kept),
			report.F("dry_run", opts.DryRun),
		),
	})

	return outcomeSucceeded
}

// dropHostTag returns tags without the host tag when opts.AllHosts is set, so
// that retention applies across every host that writes to the repository.
func dropHostTag(tags []string, opts Options) []string {
	if !opts.AllHosts {
		return tags
	}

	return slices.DeleteFunc(tags, func(tag string) bool {
		return strings.HasPrefix(tag, backup.HostTagPrefix)
	})
}

// ToResticPolicy projects a RetentionConfig onto restic's ForgetPolicy
// shape. Both the discovery loop and the surgical CLI path use this
// helper so the field mapping has a single source of truth.
func ToResticPolicy(c config.RetentionConfig) restic.ForgetPolicy {
	return restic.ForgetPolicy{
		KeepDaily:   c.KeepDaily,
		KeepWeekly:  c.KeepWeekly,
		KeepMonthly: c.KeepMonthly,
		KeepYearly:  c.KeepYearly,
	}
}

func emitSummary(reporter report.Reporter, dryRun bool, succeeded, skipped, failed int) {
	message := fmt.Sprintf(
		"Forget complete: %d succeeded, %d skipped, %d failed.", succeeded, skipped, failed,
	)
	if dryRun {
		message = fmt.Sprintf(
			"Forget complete (dry-run): %d would succeed, %d skipped, %d failed.",
			succeeded, skipped, failed,
		)
	}

	reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Name:    "forget.summary",
		Message: message,
		Fields: []report.Field{
			report.F("succeeded", succeeded),
			report.F("skipped", skipped),
			report.F("failed", failed),
			report.F("dry_run", dryRun),
		},
	})
}

// Describe returns summary as the start of a sentence, for example
// "Forgot 2 of 9 snapshots".
func Describe(summary restic.ForgetSummary, dryRun bool) string {
	verb := "Forgot"
	if dryRun {
		verb = "Would forget"
	}

	return fmt.Sprintf("%s %d of %d snapshots",
		verb, summary.Removed, summary.Removed+summary.Kept)
}
