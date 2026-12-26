package cli

import (
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/report"
)

// planAction is what a backup would do with a target.
type planAction string

const (
	planBackup     planAction = "backup"
	planRunCommand planAction = "run_command"
	planSkip       planAction = "skip"
	planFail       planAction = "fail"
)

const reasonReplaced = "replaced by pre-backup stream"

// planStep is one step of a dry run. The steps that concern the whole container
// carry its first target.
type planStep struct {
	action planAction
	target discovery.Target
	spec   filter.Spec
	reason string
	err    error
}

// planGroup returns what a backup would do with the targets of one container.
func planGroup(group []discovery.Target, preBackupEnabled bool) []planStep {
	first := group[0]

	spec, hasSpec, err := filter.PreBackup(first)

	switch {
	case !preBackupEnabled || (err == nil && !hasSpec):
		return planVolumes(group, "")
	case err != nil:
		return []planStep{{action: planFail, target: first, spec: spec, reason: "", err: err}}
	}

	command := planStep{action: planRunCommand, target: first, spec: spec, reason: "", err: nil}

	replaced := ""
	if spec.Mode == filter.ModeReplace {
		replaced = reasonReplaced
	}

	return append([]planStep{command}, planVolumes(group, replaced)...)
}

// planVolumes plans a backup of each volume. A non-empty skipReason skips all.
func planVolumes(group []discovery.Target, skipReason string) []planStep {
	steps := make([]planStep, 0, len(group))

	for _, target := range group {
		reason := cmp.Or(skipReason, target.Mount.SkipReason())

		action := planBackup
		if reason != "" {
			action = planSkip
		}

		//nolint:exhaustruct_v5 // only a command has a spec, only a failure an error
		steps = append(steps, planStep{action: action, target: target, reason: reason})
	}

	return steps
}

func (s planStep) fields() []report.Field {
	fields := []report.Field{
		report.F("container", s.target.Container.Name),
		report.F("action", string(s.action)),
	}

	switch s.action {
	case planRunCommand:
		return append(fields,
			report.F("command", s.spec.Command), report.F("mode", string(s.spec.Mode)))
	case planSkip:
		return append(fields,
			report.F("volume", s.target.Mount.Name), report.F("reason", s.reason))
	case planFail:
		return append(fields, report.F("error", s.err.Error()))
	case planBackup:
	}

	return append(fields, report.F("volume", s.target.Mount.Name))
}

func (s planStep) text(hostname string) string {
	container, mount := s.target.Container, s.target.Mount

	switch s.action {
	case planRunCommand:
		return fmt.Sprintf("would run: %s in %s\n", s.spec.Command, container.Name)
	case planSkip:
		return fmt.Sprintf("would skip: %s/%s: %s\n", container.Name, mount.Name, s.reason)
	case planFail:
		return fmt.Sprintf("would fail: %s: invalid pre-backup labels: %v\n", container.Name, s.err)
	case planBackup:
	}

	return fmt.Sprintf("%s (%s)\n  %s  %s → %s\n  tags: %s\n",
		container.Name, shortID(container.ID), mount.Type, mount.Name, mount.Source,
		strings.Join(backup.BuildVolumeTags(s.target, hostname), ", "))
}

func planSummary(volumes int) string {
	return fmt.Sprintf("%d volume(s) would be backed up.", volumes)
}

// emitDryRun reports what a backup would do as events.
func emitDryRun(reporter report.Reporter, targets []discovery.Target, preBackupEnabled bool) {
	volumes := 0

	for _, group := range discovery.GroupByContainer(targets) {
		for _, step := range planGroup(group, preBackupEnabled) {
			if step.action == planBackup {
				volumes++
			}

			reporter.Emit(report.Event{
				Level: report.LevelInfo, Name: "backup.plan", Fields: step.fields(),
			})
		}
	}

	reporter.Emit(report.Event{
		Level:   report.LevelInfo,
		Name:    "backup.plan.summary",
		Message: planSummary(volumes),
		Fields:  []report.Field{report.F("volumes", volumes)},
	})
}

// printDryRun writes what a backup would do as text. A blank line follows each
// volume that would be backed up, and each container.
func printDryRun(
	out io.Writer, targets []discovery.Target, hostname string, preBackupEnabled bool,
) error {
	var text strings.Builder

	volumes := 0

	for _, group := range discovery.GroupByContainer(targets) {
		steps := planGroup(group, preBackupEnabled)

		for index, step := range steps {
			text.WriteString(step.text(hostname))

			if step.action == planBackup {
				volumes++
			}

			if step.action == planBackup || index == len(steps)-1 {
				text.WriteString("\n")
			}
		}
	}

	_, err := fmt.Fprintf(out, "%s%s\n", text.String(), planSummary(volumes))
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}
