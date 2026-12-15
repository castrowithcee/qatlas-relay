package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// runRole runs a role for the signed-in user until the test ends.
func runRole(t *testing.T, role state.Role) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx, role, state.ModeUser) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

func object(t *testing.T, args ...string) map[string]any {
	t.Helper()
	code, out, errOut := run(t, append([]string{"--output", "json"}, args...)...)
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil {
		t.Fatalf("%q: code %d, output %q, stderr %q, err %v", args, code, out, errOut, err)
	}
	return got
}

func TestInviteAndJoin(t *testing.T) {
	userHome(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	config := server.DefaultConfig()
	config.Listen = l.Addr().String()
	if err := errors.Join(l.Close(), server.SaveConfig(state.ModeUser, config)); err != nil {
		t.Fatal(err)
	}
	runRole(t, state.RoleServer)
	says := func(want string, args ...string) {
		t.Helper()
		if _, out, errOut := run(t, args...); !strings.Contains(out+errOut, want) {
			t.Errorf("%q: output %q, stderr %q", args, out, errOut)
		}
	}
	testwait.Until(t, 20*time.Second, "the server to answer", func() bool {
		code, _, _ := run(t, "member", "list")
		return code == 0
	})
	says("no members yet", "member", "list")
	says("No invitation is open", "invite", "list")

	_, out, _ := run(t, "invite", "add", "Bob")
	if !strings.Contains(out, "sh -c '") || !strings.Contains(out, "irm https://") || strings.Count(out, "qrelay1.") != 2 {
		t.Errorf("got %q", out)
	}
	says("Bob", "invite", "list")
	says("withdrawn", "invite", "remove", "1")
	says("no open invitation 1", "invite", "remove", "1")
	says("no number of an invitation", "invite", "remove", "x")
	says("no member has the name", "invite", "add", "Ada", "--another-machine")
	says("no complete invitation", "join", "qrelay1.abc")

	command, _ := object(t, "invite", "add", "Ada")["shell"].(string)
	// The invitation is nowhere but in the new command.
	if _, out, _ := run(t, "--output", "json", "invite", "list"); strings.Contains(out, "qrelay1.") {
		t.Errorf("the list shows the secret: %s", out)
	}
	if got := object(t, "join", command, "--name", "laptop"); got["running"] != false || got["waiting"] != false || got["code"] == "" {
		t.Fatalf("got %v", got)
	}
	says("laptop", "member", "list")

	runRole(t, state.RoleClient)
	testwait.Until(t, 20*time.Second, "the client to connect", func() bool {
		_, out, _ := run(t, "status")
		return strings.Contains(out, "The client is connected to")
	})
	says("laptop", "machine", "list")
	says("no machine with this code", "machine", "confirm", "AAAAA-BBBBB")
	_, out, _ = run(t, "--output", "json", "status")
	if !strings.Contains(out, `"person":"Ada"`) || !strings.Contains(out, `"unconfirmed":false,"waiting_machines":0`) {
		t.Errorf("got %s", out)
	}
}
