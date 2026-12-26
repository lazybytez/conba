package restic_test

import (
	"context"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/restic"
)

func TestSanitizeStderr_RedactsCredentials(t *testing.T) {
	t.Parallel()

	in := []byte("  Fatal: repo at s3:https://KEY:SECRET@host/bucket unreachable\n")

	got := restic.SanitizeStderr(in, false)

	if strings.Contains(got, "SECRET") {
		t.Errorf("sanitized stderr still contains the secret: %q", got)
	}

	if !strings.Contains(got, "s3:https://KEY:***@host/bucket") {
		t.Errorf("sanitized stderr lost the redacted url: %q", got)
	}

	if strings.HasPrefix(got, " ") || strings.HasSuffix(got, "\n") {
		t.Errorf("sanitized stderr not trimmed: %q", got)
	}
}

func TestSanitizeStderr_BoundsLongOutput(t *testing.T) {
	t.Parallel()

	in := []byte(strings.Repeat("x", 10*1024) + "TAIL")

	got := restic.SanitizeStderr(in, false)

	const maxWithMarker = 4*1024 + 64
	if len(got) > maxWithMarker {
		t.Errorf("sanitized stderr length = %d, want <= %d", len(got), maxWithMarker)
	}

	if !strings.HasSuffix(got, "TAIL") {
		t.Errorf("sanitized stderr should keep the tail, got suffix %q", got[len(got)-8:])
	}

	if !strings.Contains(got, "truncated") {
		t.Errorf("truncated output should be marked, got %q", got[:20])
	}
}

func TestCommandFailure_FloodedStderrStaysSafe(t *testing.T) {
	t.Parallel()

	url := "s3:https://KEY:" + strings.Repeat("SECRET", 400) + "@host/bucket"
	stderr := strings.Repeat("retry "+url+"\n", 200) + "Fatal: gave up"

	_, err := failingClient(t, 1, stderr).Snapshots(context.Background(), nil)
	if err == nil {
		t.Fatal("Snapshots() = nil, want an error")
	}

	if strings.Contains(err.Error(), "SECRET") {
		t.Error("the error contains a part of the secret")
	}

	if !strings.HasSuffix(err.Error(), "Fatal: gave up") {
		t.Error("the error lost the end of the output")
	}

	if !strings.Contains(err.Error(), "truncated") {
		t.Error("the error does not say that output was cut")
	}
}

func TestSanitizeStderr_ReadsJSON(t *testing.T) {
	t.Parallel()

	stderr := `/nope does not exist, skipping
{"message_type":"error","error":{"message":"open /b: permission denied"},"during":"archival"}
{"message_type":"exit_error","code":1,"message":"Fatal: open rest:https://u:s\u0065cret@host/: refused"}
{"other":1}
`
	want := `/nope does not exist, skipping
open /b: permission denied
Fatal: open rest:https://u:***@host/: refused
{"other":1}`

	if got := restic.SanitizeStderr([]byte(stderr), false); got != want {
		t.Errorf("SanitizeStderr() = %q, want %q", got, want)
	}
}
