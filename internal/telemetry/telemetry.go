// Package telemetry sends traces and metrics to an OTLP collector. The standard
// OTEL_* environment variables configure it, and nothing is sent without them.
package telemetry

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lazybytez/conba/internal/support/redact"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
)

const (
	scope = "github.com/lazybytez/conba"

	// flushTimeout limits how long an unreachable collector delays the exit.
	flushTimeout = 5 * time.Second
)

// Setup starts to collect the signals that the environment has an endpoint for.
// host and version describe this conba in every signal.
func Setup(ctx context.Context, host, version string) error {
	traces, metrics := enabled("TRACES"), enabled("METRICS")
	if !traces && !metrics {
		return nil
	}

	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(
			attribute.String("service.name", "conba"),
			attribute.String("service.version", version),
			attribute.String("service.instance.id", host),
			attribute.String("host.name", host),
		),
		resource.WithFromEnv(),
	)
	if err != nil {
		return fmt.Errorf("describe telemetry source: %w", err)
	}

	if traces {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return fmt.Errorf("create trace exporter: %w", err)
		}

		otel.SetTracerProvider(trace.NewTracerProvider(
			trace.WithBatcher(exporter), trace.WithResource(res)))
	}

	if metrics {
		exporter, err := otlpmetrichttp.New(ctx)
		if err != nil {
			return fmt.Errorf("create metric exporter: %w", err)
		}

		otel.SetMeterProvider(metric.NewMeterProvider(
			metric.WithReader(metric.NewPeriodicReader(exporter)),
			metric.WithResource(res),
			metric.WithView(onlyConba)))
	}

	return nil
}

// Shutdown sends what is left. It also works after ctx was canceled.
func Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()

	var errs []error

	for _, provider := range []any{otel.GetTracerProvider(), otel.GetMeterProvider()} {
		stoppable, ok := provider.(interface {
			Shutdown(ctx context.Context) error
		})
		if ok {
			errs = append(errs, stoppable.Shutdown(ctx))
		}
	}

	err := errors.Join(errs...)
	if err != nil {
		return fmt.Errorf("send telemetry: %w", err)
	}

	return nil
}

// StartSpan starts a span below the one in ctx. The returned function ends it
// with the error of the operation, which may be nil.
func StartSpan(
	ctx context.Context, name string, attributes ...attribute.KeyValue,
) (context.Context, func(error)) {
	//nolint:spancheck // the returned function ends the span
	ctx, span := otel.Tracer(scope).Start(ctx, name)
	span.SetAttributes(attributes...)

	//nolint:spancheck // see above
	return ctx, func(err error) {
		if err != nil {
			span.SetStatus(codes.Error, redact.Credentials(err.Error()))
		}

		span.End()
	}
}

// onlyConba drops the metrics that libraries record on their own.
func onlyConba(instrument metric.Instrument) (metric.Stream, bool) {
	//nolint:exhaustruct_v5 // the other fields only matter for a kept metric
	dropped := metric.Stream{Name: instrument.Name, Aggregation: metric.AggregationDrop{}}

	return dropped, instrument.Scope.Name != scope
}

func enabled(signal string) bool {
	if strings.EqualFold(os.Getenv("OTEL_SDK_DISABLED"), "true") ||
		os.Getenv("OTEL_"+signal+"_EXPORTER") == "none" {
		return false
	}

	return cmp.Or(
		os.Getenv("OTEL_EXPORTER_OTLP_"+signal+"_ENDPOINT"),
		os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
	) != ""
}
