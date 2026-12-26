//go:build e2e

package e2e_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// collector stands in for an OTLP collector and keeps what it receives by path.
type collector struct {
	mu       sync.Mutex
	received map[string]string
}

func (c *collector) ServeHTTP(_ http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.received[request.URL.Path] += string(body)
}

func startCollector(t *testing.T) (*collector, []string) {
	t.Helper()

	sink := &collector{mu: sync.Mutex{}, received: map[string]string{}}
	server := httptest.NewServer(sink)
	t.Cleanup(server.Close)

	return sink, []string{"OTEL_EXPORTER_OTLP_ENDPOINT=" + server.URL}
}

func requireReceived(t *testing.T, sink *collector, path string, wants ...string) {
	t.Helper()

	sink.mu.Lock()
	defer sink.mu.Unlock()

	for _, want := range wants {
		if !strings.Contains(sink.received[path], want) {
			t.Errorf("%s misses %q", path, want)
		}
	}
}

// TestTelemetry_Backup asserts a backup sends its spans and metrics.
func TestTelemetry_Backup(t *testing.T) {
	cfg, _, _ := volumeRestoreSetup(t)
	sink, env := startCollector(t)
	cfg.Env = append(os.Environ(), env...)

	requireSuccess(t, runConba(t, cfg, "backup"), "conba backup")

	requireReceived(t, sink, "/v1/traces",
		"conba backup", "backup volume", "restic backup", "service.name", "host.name")
	requireReceived(t, sink, "/v1/metrics",
		"conba.command.duration", "conba.command.last_success", "conba.backup.targets",
		"conba.backup.last_success", "conba.backup.added", "conba.backup.processed")

	if strings.Contains(sink.received["/v1/metrics"], "http.client") {
		t.Error("metrics of the Docker client were sent")
	}
}

// TestTelemetry_DryRunSendsNoMetrics asserts a dry run does not look like a
// successful backup.
func TestTelemetry_DryRunSendsNoMetrics(t *testing.T) {
	cfg, _, _ := volumeRestoreSetup(t)
	sink, env := startCollector(t)
	cfg.Env = append(os.Environ(), env...)

	requireSuccess(t, runConba(t, cfg, "backup", "--dry-run"), "conba backup --dry-run")

	requireReceived(t, sink, "/v1/traces", "conba backup")

	if strings.Contains(sink.received["/v1/metrics"], "conba.command") {
		t.Error("a dry run sent metrics")
	}
}

// TestTelemetry_CollectorDown asserts a backup succeeds, and warns, without its
// collector.
func TestTelemetry_CollectorDown(t *testing.T) {
	cfg, _, _ := volumeRestoreSetup(t)

	cfg.Env = append(os.Environ(), "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:1")

	start := time.Now()
	result := runConba(t, cfg, "status")

	requireSuccess(t, result, "conba status without a collector")

	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Errorf("conba took %s without a collector", elapsed)
	}

	if !strings.Contains(result.Stderr, "telemetry") {
		t.Errorf("stderr has no telemetry warning: %q", result.Stderr)
	}
}
