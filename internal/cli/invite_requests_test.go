package cli

import (
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func TestInviteWithRequests(t *testing.T) {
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
	admitBob(t)

	says("belongs to an --ask", "invite", "add", "Ada", "--reason", "x", "--ask", "ssh")
	says("given twice", "invite", "add", "Ada", "--ask", "ssh", "--for", "Bob", "--for", "Bob")
	says("qrelay member operator", "invite", "add", "Ada", "--ask", "ssh")
	says("No invitation is open", "invite", "list")
	says("Bob", "member", "operator", "Bob")

	says(`After joining, Eve is asked for: "ssh" for "Bob" ("a; b, \"c\""); "web" for "Bob"`,
		"invite", "add", "Eve", "--ask", "ssh", "--reason", `a; b, "c"`, "--ask", "web", "--for", "Bob")
	says(`"web" for "Bob"`, "invite", "list")
	says(`"service":"web"`, "--output", "json", "invite", "list")
	says(`"web" for`, "--output", "compact", "invite", "list")

	command, _ := object(t, "invite", "add", "Ada", "--ask", "ssh", "--reason", "Backups")["shell"].(string)
	runRole(t, state.RoleClient)
	testwait.Until(t, 20*time.Second, "the client to run", func() bool {
		_, out, _ := run(t, "status")
		return strings.Contains(out, "belongs to no relay yet")
	})
	_, out, errOut := run(t, "join", command, "--name", "laptop")
	for _, want := range []string{"1 request for access waits", "Bob", "ssh", "Backups", "qrelay request confirm"} {
		if !strings.Contains(out, want) {
			t.Errorf("the join lacks %q: %q, stderr %q", want, out, errOut)
		}
	}
	says("shares nothing", "share", "list")
}
