package precondition_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lazybytez/conba/internal/support/precondition"
)

var errPlain = errors.New("plain")

func TestMark(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("outer: %w", precondition.Mark(errPlain))

	if !precondition.Matches(err) {
		t.Error("Matches() = false for a wrapped marked error")
	}

	if !errors.Is(err, errPlain) {
		t.Error("the marked error is no longer in the chain")
	}

	if got := err.Error(); got != "outer: plain" {
		t.Errorf("Error() = %q, want %q", got, "outer: plain")
	}
}

func TestMatches_UnmarkedErrors(t *testing.T) {
	t.Parallel()

	if precondition.Matches(errPlain) || precondition.Matches(nil) {
		t.Error("Matches() = true for an unmarked error")
	}
}

func TestNew_KeepsIdentity(t *testing.T) {
	t.Parallel()

	first, second := precondition.New("same"), precondition.New("same")

	if !errors.Is(fmt.Errorf("x: %w", first), first) {
		t.Error("a sentinel does not match itself")
	}

	if errors.Is(first, second) {
		t.Error("two sentinels with the same text match each other")
	}
}
