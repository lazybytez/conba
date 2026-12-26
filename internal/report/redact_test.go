package report_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/report"
)

const secretURL = "rest:https://user:topsecret@host/repo"

func TestReporter_MasksURLCredentials(t *testing.T) {
	t.Parallel()

	for _, mode := range []report.Mode{report.ModeText, report.ModeJSON} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			report.New(mode, report.NewStream(&buf, true), report.NewStream(&buf, true)).
				Emit(report.Event{
					Name:    "repo.status",
					Message: "Repository " + secretURL,
					Fields:  []report.Field{report.F("repository", secretURL)},
				})

			got := buf.String()
			if strings.Contains(got, "topsecret") {
				t.Errorf("output contains the password: %q", got)
			}

			if !strings.Contains(got, "rest:https://user:***@host/repo") {
				t.Errorf("output lost the masked url: %q", got)
			}
		})
	}
}
