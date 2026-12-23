package forget_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/forget"
)

var errPrune = errors.New("prune failed")

func TestRun_PrunesOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		forgetErrs []error
		dryRun     bool
		want       int
	}{
		{"all succeed", nil, false, 1},
		{"one succeeds", []error{errForget}, false, 1},
		{"all fail", []error{errForget, errForget}, false, 0},
		{"dry run", nil, true, 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			forgetFn, calls := stubForgetFn(test.forgetErrs...)
			prunes := 0
			opts := defaultOpts()
			opts.DryRun = test.dryRun
			opts.Prune = func(context.Context) error {
				prunes++

				return nil
			}

			_ = forget.Run(context.Background(), []discovery.Target{
				makeForgetTarget("app", "data", nil), makeForgetTarget("db", "data", nil),
			}, forgetFn, policy(1, 0, 0, 0), opts, textReporter(&bytes.Buffer{}))

			if prunes != test.want {
				t.Errorf("pruned %d times, want %d", prunes, test.want)
			}

			for _, call := range *calls {
				if call.opts.Prune {
					t.Error("a single target was pruned")
				}
			}
		})
	}
}

func TestRun_PruneFailureFailsTheCycle(t *testing.T) {
	t.Parallel()

	forgetFn, _ := stubForgetFn()
	opts := defaultOpts()
	opts.Prune = func(context.Context) error { return errPrune }

	var buf bytes.Buffer

	err := forget.Run(context.Background(),
		[]discovery.Target{makeForgetTarget("app", "data", nil)},
		forgetFn, policy(1, 0, 0, 0), opts, textReporter(&buf))

	var runErr *forget.RunError
	if !errors.As(err, &runErr) || runErr.Succeeded != 1 {
		t.Fatalf("Run() error = %v, want a RunError with one success", err)
	}

	if !errors.Is(err, errPrune) {
		t.Errorf("Run() error = %v, want the prune error as the cause", err)
	}

	if !strings.Contains(buf.String(), "Failed prune") {
		t.Errorf("output does not mention the failed prune: %q", buf.String())
	}
}
