package telemetry_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/telemetry"
	"go.opentelemetry.io/otel"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

var errRepository = errors.New("open https://user:s3cret@backup.example/repo: refused")

// collect returns what conba sends to a collector while work runs.
func collect(t *testing.T, work func(ctx context.Context)) string {
	t.Helper()

	bodies := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, request *http.Request) {
			body, _ := io.ReadAll(request.Body)
			bodies <- request.URL.Path + string(body)
		}))
	t.Cleanup(server.Close)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	t.Cleanup(func() {
		otel.SetTracerProvider(tracenoop.NewTracerProvider())
		otel.SetMeterProvider(metricnoop.NewMeterProvider())
	})

	err := telemetry.Setup(t.Context(), "web1", "1.0.0")
	if err != nil {
		t.Fatalf("Setup() error = %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	work(ctx)
	cancel()

	err = telemetry.Shutdown(ctx)
	if err != nil {
		t.Fatalf("Shutdown() after an interrupt: error = %v", err)
	}

	close(bodies)

	var received strings.Builder
	for body := range bodies {
		received.WriteString(body)
	}

	return received.String()
}

//nolint:paralleltest // sets the environment and the global providers
func TestTelemetry_MasksCredentialsInErrors(t *testing.T) {
	received := collect(t, func(ctx context.Context) {
		_, end := telemetry.StartSpan(ctx, "restic backup")
		end(errRepository)
	})

	if !strings.Contains(received, "backup.example") {
		t.Errorf("the error is missing: %q", received)
	}

	if strings.Contains(received, "s3cret") {
		t.Errorf("the password was sent: %q", received)
	}
}

//nolint:paralleltest // sets the environment and the global providers
func TestTelemetry_LastSuccessNeedsSuccess(t *testing.T) {
	for outcome, want := range map[string]bool{
		telemetry.OutcomeSuccess: true,
		telemetry.OutcomePartial: false,
		telemetry.OutcomeFailure: false,
	} {
		t.Run(outcome, func(t *testing.T) {
			received := collect(t, func(ctx context.Context) {
				telemetry.RecordCommand(ctx, "conba backup", outcome, 1)
			})

			if !strings.Contains(received, "conba.command.duration") {
				t.Errorf("the duration is missing: %q", received)
			}

			if got := strings.Contains(received, "conba.command.last_success"); got != want {
				t.Errorf("last success sent = %v, want %v", got, want)
			}
		})
	}
}

func TestSetup_SendsNothingUnlessAsked(t *testing.T) {
	for _, env := range [][2]string{
		{"OTEL_SDK_DISABLED", "true"},
		{"OTEL_TRACES_EXPORTER", "none"},
	} {
		t.Run(env[0], func(t *testing.T) {
			t.Setenv("OTEL_METRICS_EXPORTER", "none")
			t.Setenv(env[0], env[1])

			received := collect(t, func(ctx context.Context) {
				_, end := telemetry.StartSpan(ctx, "restic backup")
				end(nil)
			})
			if received != "" {
				t.Errorf("sent %q", received)
			}
		})
	}
}
