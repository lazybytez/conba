package report_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/lazybytez/conba/internal/report"
)

func TestReporter_WarnWritesToDiagnosticsOnly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mode  report.Mode
		check func(t *testing.T, diagnostics []byte)
	}{
		{report.ModeText, func(t *testing.T, diagnostics []byte) {
			t.Helper()

			if got := string(diagnostics); got != "WARNING: disk is slow\n" {
				t.Errorf("Warn() wrote %q", got)
			}
		}},
		{report.ModeJSON, func(t *testing.T, diagnostics []byte) {
			t.Helper()

			var event map[string]any

			err := json.Unmarshal(diagnostics, &event)
			if err != nil {
				t.Fatalf("decode %q: %v", diagnostics, err)
			}

			for key, want := range map[string]any{
				"level": "warn", "event": "disk.slow", "message": "disk is slow", "disk": "sda",
			} {
				if event[key] != want {
					t.Errorf("%s = %v, want %v", key, event[key], want)
				}
			}
		}},
	}

	for _, test := range tests {
		t.Run(string(test.mode), func(t *testing.T) {
			t.Parallel()

			var out, diagnostics bytes.Buffer

			reporter := report.New(test.mode,
				report.NewStream(&out, false), report.NewStream(&diagnostics, false))
			reporter.Warn("disk.slow", "disk is slow", report.F("disk", "sda"))

			if out.Len() != 0 {
				t.Errorf("Warn() wrote %q to the results", out.String())
			}

			test.check(t, diagnostics.Bytes())
		})
	}
}
