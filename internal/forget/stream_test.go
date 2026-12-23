package forget_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/forget"
)

func streamLabels() map[string]string {
	return map[string]string{
		filter.LabelPreBackupCommand: "dump",
		filter.LabelRetention:        "3d",
	}
}

func TestRun_AppliesRetentionToStreamSnapshots(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeForgetTarget("db", "data", streamLabels()),
		makeForgetTarget("db", "logs", streamLabels()),
		makeForgetTarget("app", "files", nil),
	}

	tests := []struct {
		name     string
		enabled  bool
		allHosts bool
		want     [][]string
	}{
		{"enabled", true, false, [][]string{{"container=db", "hostname=host1", "kind=stream"}}},
		{"all hosts", true, true, [][]string{{"container=db", "kind=stream"}}},
		{"disabled", false, false, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			forgetFn, calls := stubForgetFn()
			opts := defaultOpts()
			opts.Streams = test.enabled
			opts.AllHosts = test.allHosts

			var buf bytes.Buffer

			err := forget.Run(context.Background(), targets, forgetFn,
				policy(1, 0, 0, 0), opts, textReporter(&buf))
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			var got [][]string

			for _, call := range *calls {
				if slices.Contains(call.tags, "kind=stream") {
					got = append(got, call.tags)

					if call.policy.KeepDaily != 3 {
						t.Errorf("stream policy = %+v, want the label's", call.policy)
					}
				}
			}

			if !slices.EqualFunc(got, test.want, slices.Equal) {
				t.Errorf("stream calls = %v, want %v", got, test.want)
			}

			if strings.Contains(buf.String(), "db stream") != test.enabled {
				t.Errorf("output = %q", buf.String())
			}
		})
	}
}

func TestRun_WarnsOncePerContainerAboutEmptyLabel(t *testing.T) {
	t.Parallel()

	labels := map[string]string{filter.LabelRetention: "0d"}
	forgetFn, _ := stubForgetFn()

	var buf bytes.Buffer

	err := forget.Run(context.Background(), []discovery.Target{
		makeForgetTarget("db", "data", labels), makeForgetTarget("db", "logs", labels),
	}, forgetFn, policy(1, 0, 0, 0), defaultOpts(), textReporter(&buf))
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if got := strings.Count(buf.String(), "WARNING: "); got != 1 {
		t.Errorf("%d warnings, want 1:\n%s", got, buf.String())
	}
}
