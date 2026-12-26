package forget

import (
	"fmt"
	"strings"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/report"
)

// scope is a set of snapshots that one retention policy applies to: those of a
// volume, or those of a container's pre-backup command.
type scope struct {
	target           discovery.Target
	tags             []string
	stream           bool
	firstOfContainer bool
}

// buildScopes returns a scope per target. With opts.Streams the scope for the
// stream snapshots precedes those of the container's volumes. Containers with
// invalid pre-backup labels get none, backup reports these labels.
func buildScopes(targets []discovery.Target, opts Options) []scope {
	scopes := make([]scope, 0, len(targets))
	seen := make(map[string]bool)

	for _, target := range targets {
		first := !seen[target.Container.ID]
		seen[target.Container.ID] = true

		if first && opts.Streams {
			_, hasSpec, err := filter.PreBackup(target)
			if err == nil && hasSpec {
				tags := backup.BuildStreamTags(target.Container.Name, opts.Hostname)
				scopes = append(scopes, scope{
					target: target, tags: dropHostTag(tags, opts),
					stream: true, firstOfContainer: true,
				})
				first = false
			}
		}

		tags := backup.BuildTags(target, opts.Hostname)
		scopes = append(scopes, scope{
			target: target, tags: dropHostTag(tags, opts),
			stream: false, firstOfContainer: first,
		})
	}

	return scopes
}

func (s scope) name() string {
	if s.stream {
		return s.target.Container.Name + " stream"
	}

	return s.target.Container.Name + "/" + s.target.Mount.Name
}

func (s scope) event() string {
	if s.stream {
		return "forget.stream"
	}

	return "forget.target"
}

// fields returns the event fields that identify the scope, followed by extra.
func (s scope) fields(extra ...report.Field) []report.Field {
	fields := []report.Field{report.F("container", s.target.Container.Name)}
	if !s.stream {
		fields = append(fields, report.F("volume", s.target.Mount.Name))
	}

	return append(fields, extra...)
}

// warnEmptyLabel warns when the retention label of a container is valid but
// keeps nothing, because the global policy then applies.
func warnEmptyLabel(target discovery.Target, reporter report.Reporter) {
	raw := target.Container.Labels[filter.LabelRetention]

	policy, err := ParseRetentionLabel(raw)
	if err != nil || strings.TrimSpace(raw) == "" || !policy.IsEmpty() {
		return
	}

	reporter.Emit(report.Event{
		Level: report.LevelWarn,
		Style: report.StyleWarning,
		Name:  "forget.label_ignored",
		Message: fmt.Sprintf(
			"%s: retention label %q keeps nothing, using the global policy",
			target.Container.Name, raw,
		),
		Fields: []report.Field{
			report.F("container", target.Container.Name),
			report.F("label", raw),
		},
	})
}
