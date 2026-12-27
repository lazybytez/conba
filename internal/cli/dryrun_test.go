package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/cli"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/runtime"
)

func invalidLabelTarget() discovery.Target {
	return discovery.Target{
		Container: runtime.ContainerInfo{
			ID: "abc123def456", Name: "db", Mounts: nil,
			Labels: map[string]string{
				"conba.pre-backup.command": "dump",
				"conba.pre-backup.mode":    "sometimes",
			},
		},
		Mount: runtime.MountInfo{
			Type: runtime.MountTypeVolume, Name: "data", Source: "/src",
			Destination: "/data", ReadOnly: false,
		},
	}
}

func TestDryRun_InvalidLabels(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{invalidLabelTarget()}

	var text bytes.Buffer

	err := cli.PrintDryRun(&text, targets, testHost1, true)
	if err != nil {
		t.Fatalf("PrintDryRun() error = %v", err)
	}

	for _, want := range []string{"would fail: db", "sometimes", "0 volume(s) would be backed up."} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text misses %q:\n%s", want, text.String())
		}
	}

	var events bytes.Buffer

	stream := report.NewStream(&events, true)
	cli.EmitDryRun(report.New(report.ModeJSON, stream, stream), targets, true)

	for _, want := range []string{`"action":"fail"`, `"volumes":0`} {
		if !strings.Contains(events.String(), want) {
			t.Errorf("events miss %s:\n%s", want, events.String())
		}
	}
}

func TestDryRun_InvalidLabelsAreIgnoredWhileTurnedOff(t *testing.T) {
	t.Parallel()

	var text bytes.Buffer

	err := cli.PrintDryRun(&text, []discovery.Target{invalidLabelTarget()}, testHost1, false)
	if err != nil {
		t.Fatalf("PrintDryRun() error = %v", err)
	}

	if !strings.Contains(text.String(), "1 volume(s) would be backed up.") {
		t.Errorf("volume is missing:\n%s", text.String())
	}
}
