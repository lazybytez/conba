package cli

import (
	"context"
	"time"

	"github.com/lazybytez/conba/internal/build"
	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/logging"
	"github.com/lazybytez/conba/internal/support/redact"
	"github.com/lazybytez/conba/internal/telemetry"
	"github.com/spf13/cobra"
	"go.opentelemetry.io/otel"
	"go.uber.org/zap"
)

type finishKey struct{}

// startTelemetry begins the span of cmd. Telemetry never fails a command, its
// problems are only logged.
func startTelemetry(cmd *cobra.Command) {
	ctx := cmd.Context()
	logger := logging.FromContext(ctx)
	warn := func(err error) {
		logger.Warn("telemetry failed", zap.String("error", redact.Credentials(err.Error())))
	}

	otel.SetErrorHandler(otel.ErrorHandlerFunc(warn))

	err := telemetry.Setup(ctx, config.FromContext(ctx).Hostname, build.ComputeVersionString())
	if err != nil {
		warn(err)
	}

	start := time.Now()
	name := cmd.CommandPath()
	ctx, endSpan := telemetry.StartSpan(ctx, name)

	finish := func(err error) {
		endSpan(err)

		if !flagBool(cmd.Flags(), "dry-run") {
			telemetry.RecordCommand(ctx, name, commandOutcome(err), time.Since(start))
		}

		err = telemetry.Shutdown(ctx)
		if err != nil {
			warn(err)
		}
	}

	cmd.SetContext(context.WithValue(ctx, finishKey{}, finish))
}

// finishTelemetry sends the telemetry of cmd, which ended with err.
func finishTelemetry(cmd *cobra.Command, err error) {
	finish, ok := cmd.Context().Value(finishKey{}).(func(error))
	if ok {
		finish(err)
	}
}

func commandOutcome(err error) string {
	switch {
	case err == nil:
		return telemetry.OutcomeSuccess
	case exitCode(err) == exitPartialFail:
		return telemetry.OutcomePartial
	default:
		return telemetry.OutcomeFailure
	}
}
