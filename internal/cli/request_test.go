package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// runBob connects the machine that admitBob left in root until the test ends.
func runBob(t *testing.T, root string) *client.Client {
	t.Helper()
	var store *state.Store
	t.Run("open", func(t *testing.T) {
		t.Setenv(state.RootEnv, root)
		var err error
		if store, err = state.Open(state.RoleClient, state.ModeSystem); err != nil {
			t.Fatal(err)
		}
	})
	key, err := client.MachineKey(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	relay, _, err := client.LoadRelay(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	bob := client.New(relay, key, "v0.1.0")
	bob.Store = store
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); bob.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		<-done
		_ = store.Close()
	})
	return bob
}

// asker asks Ada from Bob's machine and waits until her client has the request.
type asker func(reason string) client.AccessRequest

func newAsker(t *testing.T, bob *client.Client) asker {
	return func(reason string) client.AccessRequest {
		t.Helper()
		var made client.AccessRequest
		testwait.Until(t, 20*time.Second, "Bob to ask Ada", func() bool {
			var err error
			made, err = bob.Ask(t.Context(), client.AskRequest{Person: "Ada", Service: "shell", Reason: reason})
			return err == nil
		})
		testwait.Until(t, 20*time.Second, "Ada to get the request", func() bool {
			_, out, _ := run(t, "--output", "json", "request", "list")
			return strings.Contains(out, made.ID)
		})
		return made
	}
}

func requestList(t *testing.T) []map[string]any {
	t.Helper()
	_, out, _ := run(t, "--output", "json", "request", "list")
	var list []map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("got %s, err %v", out, err)
	}
	return list
}

// testRequests has Ada, whose client runs and shares ssh, ask Bob and answer him, while the two see each other.
func testRequests(t *testing.T, says func(string, ...string), root string) {
	says("made and got no requests", "request", "list")
	says("knows nobody", "request", "ask", "Eve", "ssh")
	says("no single open request", "request", "confirm", "0000000000000000", "--service", "ssh")

	ask := newAsker(t, runBob(t, root))
	testRequestConfirm(t, says, ask("one").ID[:8])

	second := ask("two")
	says("The request is declined.", "request", "decline", second.ID[:8])
	says("no single open request", "request", "decline", second.ID[:8])

	says("Bob was asked.", "request", "ask", "Bob", "web", "--reason", "three")
	for _, r := range requestList(t) {
		if r["direction"] == "made" {
			says("The request is withdrawn.", "request", "withdraw", r["id"].(string))
		}
	}
}

func testRequestConfirm(t *testing.T, says func(string, ...string), id string) {
	says("1 request for access waits for your answer", "status")
	if _, out, _ := run(t, "--output", "json", "status"); !strings.Contains(out, `"waiting_requests":1`) {
		t.Errorf("got %s", out)
	}
	list := requestList(t)
	if len(list) != 1 || list[0]["direction"] != "received" || list[0]["state"] != "open" || list[0]["asker"] != "Bob" || list[0]["expires"] == "" {
		t.Fatalf("got %v", list)
	}
	code, _ := list[0]["for_code"].(string)

	// Without an answer the command says what it would open, and changes nothing.
	for _, extra := range [][]string{nil, {"--yes"}} {
		args := append([]string{"request", "confirm", id, "--service", "web", "--target", "8080"}, extra...)
		status, out, errOut := run(t, args...)
		for _, want := range []string{"Bob", code, "code not compared", "web, shared now with the target 8080", "laptop", `"shell"`, "--for-code " + code} {
			if status == 0 || !strings.Contains(out+errOut, want) {
				t.Errorf("%q: code %d, output %q, stderr %q lacks %q", args, status, out, errOut, want)
			}
		}
	}
	says("another security code", "request", "confirm", id, "--service", "ssh", "--for-code", "AAAAA-BBBBB", "--yes")
	says("no service is shared", "request", "confirm", id, "--service", "web", "--for-code", code, "--yes")
	if _, out, _ := run(t, "share", "list"); strings.Contains(out, "web") {
		t.Errorf("shared without a confirmation: %s", out)
	}

	got := object(t, "request", "confirm", id, "--service", "web", "--target", "8080", "--for-code", code, "--yes")
	if got["service"] != "web" || got["person"] != "Bob" || got["person_code"] != code {
		t.Fatalf("got %v", got)
	}
	says("localhost:8080", "share", "list")
	says("has ended", "right", "revoke", got["id"].(string))
	says("does not share web", "share", "remove", "web")
}
