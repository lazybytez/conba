package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Attribute keys of spans and metrics.
const (
	KeyCommand   = attribute.Key("conba.command")
	KeyContainer = attribute.Key("conba.container")
	KeyVolume    = attribute.Key("conba.volume")
	KeyOutcome   = attribute.Key("conba.outcome")
)

// Values of KeyOutcome.
const (
	OutcomeSuccess = "success"
	OutcomePartial = "partial"
	OutcomeSkipped = "skipped"
	OutcomeFailure = "failure"
)

const (
	unitSeconds = "s"
	unitBytes   = "By"
)

// RecordCommand records a finished command. Only a full success moves the time
// of the last success. All metrics are gauges, because every run is a new
// process and counters would start at zero each time.
func RecordCommand(ctx context.Context, command, outcome string, duration time.Duration) {
	name := KeyCommand.String(command)

	record(ctx, "conba.command.duration", unitSeconds, "Duration of the last run.",
		duration.Seconds(), name, KeyOutcome.String(outcome))

	if outcome == OutcomeSuccess {
		record(ctx, "conba.command.last_success", unitSeconds,
			"Unix time of the last run without a failure.", now(), name)
	}
}

// RecordTargets records how many backup targets ended with outcome.
func RecordTargets(ctx context.Context, outcome string, count int) {
	record(ctx, "conba.backup.targets", "{target}", "Backup targets of the last run.",
		float64(count), KeyOutcome.String(outcome))
}

// RecordBackup records a finished backup of the target that attributes name.
func RecordBackup(
	ctx context.Context, added, processed uint64, attributes ...attribute.KeyValue,
) {
	record(ctx, "conba.backup.last_success", unitSeconds,
		"Unix time of the last backup.", now(), attributes...)
	record(ctx, "conba.backup.added", unitBytes,
		"Growth of the repository by the last backup.", float64(added), attributes...)
	record(ctx, "conba.backup.processed", unitBytes,
		"Size of the data in the last backup.", float64(processed), attributes...)
}

func record(
	ctx context.Context, name, unit, description string,
	value float64, attributes ...attribute.KeyValue,
) {
	gauge, err := otel.Meter(scope).Float64Gauge(name,
		metric.WithUnit(unit), metric.WithDescription(description))
	if err != nil {
		otel.Handle(err)

		return
	}

	gauge.Record(ctx, value, metric.WithAttributes(attributes...))
}

func now() float64 {
	return float64(time.Now().Unix())
}
