package report_test

import (
	"errors"
	"testing"

	"github.com/lazybytez/conba/internal/report"
)

func TestParseMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value   string
		want    report.Mode
		wantErr error
	}{
		{"", report.ModeText, nil},
		{"text", report.ModeText, nil},
		{"json", report.ModeJSON, nil},
		{"JSON", report.ModeJSON, nil},
		{"yaml", "", report.ErrInvalidMode},
		{"auto", "", report.ErrInvalidMode},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			t.Parallel()

			mode, err := report.ParseMode(test.value)
			if mode != test.want || !errors.Is(err, test.wantErr) {
				t.Errorf("ParseMode(%q) = %q, %v, want %q, %v",
					test.value, mode, err, test.want, test.wantErr)
			}
		})
	}
}

func TestColorEnabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tty     bool
		noColor string
		want    bool
	}{
		{"terminal", true, "", true},
		{"terminal with NO_COLOR", true, "1", false},
		{"no terminal", false, "", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := report.UseColor(test.tty, test.noColor); got != test.want {
				t.Errorf("UseColor(%v, %q) = %v, want %v", test.tty, test.noColor, got, test.want)
			}
		})
	}
}
