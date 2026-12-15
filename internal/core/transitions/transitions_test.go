package transitions

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/transition"
)

func TestRunTransitionsAppliesEachStepOnce(t *testing.T) {
	dir, applied := t.TempDir(), 0
	old := Register
	t.Cleanup(func() { Register = old })
	Register = func(string) []transition.Transition {
		return []transition.Transition{{
			ID:    "v0.1.0-example",
			Done:  func(context.Context, transition.Host) (bool, error) { return false, nil },
			Apply: func(context.Context, transition.Host) error { applied++; return nil },
		}}
	}
	var report bytes.Buffer
	for range 2 {
		if err := Run(context.Background(), dir, &report); err != nil {
			t.Fatal(err)
		}
	}
	if applied != 1 || !strings.Contains(report.String(), "v0.1.0-example") {
		t.Fatalf("applied %d times, report %q", applied, report.String())
	}
}

func TestRunTransitionsEmptyRegister(t *testing.T) {
	if err := Run(context.Background(), t.TempDir(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}
