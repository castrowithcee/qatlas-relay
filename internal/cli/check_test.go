package cli

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func TestUnreachableSaysWhoNeedsAnUpdate(t *testing.T) {
	if err := unreachable(core.Check{State: core.Reachable}); err != nil {
		t.Fatalf("reachable fails: %v", err)
	}
	for want, check := range map[string]core.Check{
		"does not answer":          {State: core.NoAnswer},
		"not connected to the":     {State: core.MachineOffline},
		"this client is not":       {State: core.ClientOffline},
		"server of the relay":      {State: core.NotCheckable, Update: core.UpdateServer},
		"machine with the service": {State: core.NotCheckable, Update: core.UpdatePeer},
	} {
		if err := unreachable(check); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v", check, err)
		}
	}
}

func TestCheckShares(t *testing.T) {
	userHome(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx, state.RoleClient, state.ModeUser) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	testwait.Until(t, 20*time.Second, "the client to answer", func() bool {
		code, _, _ := run(t, "share", "list", "--mode", "user")
		return code == 0
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	if code, _, errOut := run(t, "share", "add", "web", l.Addr().String()); code != 0 {
		t.Fatal(errOut)
	}

	code, out, errOut := run(t, "--output", "json", "share", "check", "web")
	if code != 0 || !strings.Contains(out, `"state":"reachable"`) {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
	_ = l.Close()
	code, out, errOut = run(t, "--output", "json", "share", "check")
	if code != 1 || !strings.Contains(out, `"state":"no-answer"`) || !strings.Contains(errOut, "unreachable") {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
	// Neither an unknown share nor a check of others without a right has a result.
	for _, args := range [][]string{{"share", "check", "db"}, {"right", "check", "web", "Ada", "tower"}, {"port", "check", "1"},
		{"right", "check", "web", "Ada", "tower", "--mode", "user"}} {
		if code, out, errOut := run(t, args...); code != 1 || out != "" || errOut == "" {
			t.Errorf("%q: code %d, output %q, stderr %q", args, code, out, errOut)
		}
	}
	if code, _, _ := run(t, "port", "check", "x"); code != 2 {
		t.Errorf("a bad port exits %d", code)
	}
}
