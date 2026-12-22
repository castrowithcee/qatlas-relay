package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/userservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func (f *fakeUser) Linger(context.Context) (bool, error) { return f.lingering, f.unreadable }

func (f *fakeUser) EnableLinger(context.Context) error {
	if f.refuses != nil {
		return f.refuses
	}
	f.lingering = true
	return nil
}

func TestClientFromBoot(t *testing.T) {
	h, f := userClientHost(t)
	ctx := t.Context()
	h.goos = "linux"
	if done, err := h.installForUser(ctx); err != nil || done.Start != AtSignIn {
		t.Fatalf("got %+v, err %v", done, err)
	}
	if on, err := h.checkAtBoot(ctx); err != nil || on || f.lingering {
		t.Fatalf("asking changed it: %v, err %v", on, err)
	}
	if got := disableLinger(ctx, f); got != "" {
		t.Fatalf("got %q", got)
	}

	f.refuses = nil
	if command, err := h.startAtBoot(ctx); err != nil || command != "" {
		t.Fatalf("got %q, err %v", command, err)
	}
	wantOwn(t, h, Running, AtBoot, Manage)
	if done, err := h.installForUser(ctx); err != nil || done.Start != AtBoot {
		t.Fatalf("got %+v, err %v", done, err)
	}
	f.unreadable = errors.New("no answer")
	wantOwn(t, h, Running, AtSignIn, Manage)
	f.unreadable = nil

	// Removing leaves lingering on.
	if _, err := h.removeForUser(ctx); err != nil || !f.lingering {
		t.Fatalf("lingering %v, err %v", f.lingering, err)
	}
	wantOwn(t, h, Stopped, ByHand, "")
	if got := disableLinger(ctx, f); !strings.HasPrefix(got, "loginctl disable-linger ") {
		t.Fatalf("got %q", got)
	}
}

// The system leaves enabling to an administrator, or does not answer: the client stays as it was.
func TestStartAtBootRefused(t *testing.T) {
	h, f := userClientHost(t)
	ctx := t.Context()
	h.goos = "linux"
	if _, err := h.installForUser(ctx); err != nil {
		t.Fatal(err)
	}
	f.refuses = &userservice.LingerRefusedError{Command: "loginctl enable-linger 1000"}
	if command, err := h.startAtBoot(ctx); err != nil || command != "loginctl enable-linger 1000" {
		t.Fatalf("got %q, err %v", command, err)
	}
	wantOwn(t, h, Running, AtSignIn, Manage)
	f.refuses = errors.New("no login manager")
	if command, err := h.startAtBoot(ctx); command != "" || codeOf(err) != output.CodeRuntime {
		t.Fatalf("got %q, err %v", command, err)
	}
}

func TestLeaveKeepsLingering(t *testing.T) {
	h, f := userClientHost(t)
	f.lingering = true
	relay := testRelayHere(t)
	if _, err := h.join(t.Context(), state.ModeUser, invite(t, relay, "Ada")); err != nil {
		t.Fatal(err)
	}
	connected(t)
	left, err := h.leave(t.Context(), state.ModeUser, false)
	if err != nil || left.DisableLinger == "" || !f.lingering {
		t.Fatalf("got %+v, err %v", left, err)
	}
}

func TestOtherSystemsStartNothingAtBoot(t *testing.T) {
	h, _ := userClientHost(t)
	for _, goos := range []string{"darwin", "windows"} {
		h.goos = goos
		_, err := h.checkAtBoot(t.Context())
		if codeOf(err) != output.CodeUsage || !strings.Contains(err.Error()+nextStep(err), "--mode system") {
			t.Errorf("%s: %v", goos, err)
		}
	}
}

func nextStep(err error) string {
	if e, ok := errors.AsType[*core.Error](err); ok {
		return e.NextStep
	}
	return ""
}
