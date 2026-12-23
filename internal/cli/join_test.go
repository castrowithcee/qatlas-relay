package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// runRole runs a role for the signed-in user until the test ends.
func runRole(t *testing.T, role state.Role) {
	t.Helper()
	runRoleIn(context.Background(), t, role)
}

// runRelay runs a server on a free port of loopback for the signed-in user until the test ends.
func runRelay(t *testing.T) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	config := server.DefaultConfig()
	config.Listen = l.Addr().String()
	if err := server.SaveConfig(state.ModeUser, config); err != nil {
		t.Fatal(err)
	}
	runRoleIn(service.WithListener(context.Background(), l), t, state.RoleServer)
}

func runRoleIn(ctx context.Context, t *testing.T, role state.Role) {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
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
	runRelay(t)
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
	wantNobodyConnected(t)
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
	testMembership(t, says)
}

// testMembership manages the relay with its only member, who leaves at the end.
func testMembership(t *testing.T, says func(string, ...string)) {
	testRights(t, says)
	testGroups(t, says)
	testHistory(t, says)
	testLeave(t, says)
}

// testLeave removes Ada as the operator, then Ada leaves what is left.
func testLeave(t *testing.T, says func(string, ...string)) {
	says("--yes", "member", "remove", "Ada")
	says("--yes", "leave")
	says("no member has the name", "member", "remove", "Nobody", "--yes")
	says("no single machine of Ada", "member", "remove", "Ada", "--machine", "phone", "--yes")
	says("needs the name", "member", "remove", "Ada", "--machine", "", "--yes")
	says("laptop", "member", "list")
	removed := object(t, "member", "remove", "Ada", "--machine", "laptop", "--yes")
	if removed["person"] != "Ada" || removed["person_removed"] != true || fmt.Sprint(removed["machines"]) != "[laptop]" {
		t.Fatalf("got %v", removed)
	}
	testwait.Until(t, 20*time.Second, "the client to notice", func() bool {
		_, out, _ := run(t, "status")
		return strings.Contains(out, "This machine was removed from the relay.")
	})
	// Leaving clears a machine that was removed. The client of this test was not set up, so it goes on.
	left := object(t, "leave", "--mode", "user", "--yes")
	if left["client_removed"] != false || left["problem"] != nil {
		t.Fatalf("got %v", left)
	}
	says("belongs to no relay yet", "status")
	says("belongs to no relay", "leave", "--mode", "user", "--yes")
}

func TestLeaveTellsWhatItDid(t *testing.T) {
	for want, left := range map[string]service.Left{
		"its client is removed":               {Mode: state.ModeUser},
		"started yourself still runs":         {Mode: state.ModeUser, Stays: true},
		"service remove client --mode system": {Mode: state.ModeSystem, Stays: true},
		"could not be removed: no rights":     {Mode: state.ModeUser, Problem: errors.New("no rights")},
	} {
		var b strings.Builder
		if err := writeLeft(&b, output.FormatTable, left); err != nil || !strings.Contains(b.String(), want) {
			t.Errorf("got %q, err %v, want %q", b.String(), err, want)
		}
	}
}

func TestRemovalTellsTheMachinesInEveryFormat(t *testing.T) {
	done := server.Removed{Person: "Ada", Whole: true, Machines: []string{"laptop", "phone"}}
	for format, want := range map[output.Format]string{
		output.FormatTable:   "Ada is removed with: laptop, phone.",
		output.FormatCompact: "laptop, phone",
		output.FormatJSON:    `"machines":["laptop","phone"]`,
		output.FormatTOON:    "machines[2]: laptop,phone",
	} {
		var b strings.Builder
		if err := writeRemoved(&b, format, done); err != nil || !strings.Contains(b.String(), want) {
			t.Errorf("%s: got %q, err %v, want %q", format, b.String(), err, want)
		}
	}
}

// testRights gives rights between machines of one person, which need no second client.
func testRights(t *testing.T, says func(string, ...string)) {
	says("gave no right", "right", "list")
	says("No member has a right", "member", "rights")
	contact := object(t, "contact")
	text, _ := contact["contact"].(string)
	says(text, "contact")
	says("no service is shared", "right", "give", "ssh", text)
	says("shares ssh", "share", "add", "ssh", "22")
	says("knows nobody", "right", "give", "ssh", "Bob")
	says("incomplete or changed", "right", "give", "ssh", text[:40])
	says("needs the name", "right", "give", "ssh", "Ada", "--machine", "")
	says("The security code is not compared.", "right", "give", "ssh", text)
	only := object(t, "right", "give", "ssh", text, "--contact-machine")
	if only["machine"] != "laptop" || only["person"] != "Ada" || only["person_code"] != contact["code"] || only["compared"] != false {
		t.Fatalf("got %v", only)
	}
	id, _ := only["id"].(string)
	says("counts as compared", "right", "compared", contact["code"].(string))
	_, out, _ := run(t, "--output", "json", "right", "list")
	var list []map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list) != 2 || list[0]["compared"] != true || list[0]["direction"] != "given" {
		t.Fatalf("got %s, err %v", out, err)
	}
	says(id[:8], "member", "rights")
	says("has ended", "right", "revoke", id[:8])
	says("gave no single right", "right", "revoke", id)
	_, out, _ = run(t, "--output", "json", "member", "rights")
	var left []map[string]string
	if err := json.Unmarshal([]byte(out), &left); err != nil || len(left) == 0 || left[0]["owner_machine"] != "laptop" {
		t.Fatalf("got %s, err %v", out, err)
	}
	for _, r := range left {
		if r["id"] != id {
			says("has ended", "member", "revoke", r["id"])
		}
	}
	testwait.Until(t, 20*time.Second, "the rights to end", func() bool {
		_, given, _ := run(t, "right", "list")
		_, known, _ := run(t, "member", "rights")
		return strings.Contains(given, "gave no right") && strings.Contains(known, "No member has a right")
	})
}
