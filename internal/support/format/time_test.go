package format_test

import (
	"testing"
	"time"

	"github.com/lazybytez/conba/internal/support/format"
)

func TestTime_ConvertsToUTC(t *testing.T) {
	t.Parallel()

	when := time.Date(2026, 4, 16, 18, 41, 15, 0, time.FixedZone("CEST", 2*60*60))

	if got, want := format.Time(when), "2026-04-16 16:41:15 UTC"; got != want {
		t.Errorf("Time() = %q, want %q", got, want)
	}

	if got, want := format.Timestamp(when), "2026-04-16T16:41:15Z"; got != want {
		t.Errorf("Timestamp() = %q, want %q", got, want)
	}
}
