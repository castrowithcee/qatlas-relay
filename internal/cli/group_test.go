package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// admitBob lets Bob join from a machine of his own and returns where that machine keeps its state.
func admitBob(t *testing.T) (root string) {
	t.Helper()
	command, _ := object(t, "invite", "add", "Bob")["shell"].(string)
	invitation, err := client.ParseInvitation(command)
	if err != nil {
		t.Fatal(err)
	}
	root = t.TempDir()
	t.Run("join", func(t *testing.T) {
		t.Setenv(state.RootEnv, root)
		store, err := state.Open(state.RoleClient, state.ModeSystem)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		if _, err := client.Join(t.Context(), store, invitation, "phone", "v0.1.0"); err != nil {
			t.Fatal(err)
		}
	})
	return root
}

// testGroups sorts Ada, whose client runs, and Bob into groups. Ada shares ssh. Then the server moves.
func testGroups(t *testing.T, says func(string, ...string)) {
	bob := admitBob(t)
	says("There is no group", "group", "list")
	says("You see nobody", "right", "people")
	says("no group by this name that you can choose", "right", "give-group", "ssh", "Family", "--yes")
	says("no member has the name", "group", "add", "Family", "Eve")
	says("In the group Family: Ada. The persons in it do not see each other.", "group", "add", "Family", "Ada")
	says("In the group Family: Ada, Bob.", "group", "put", "Family", "Bob")
	says("neither on nor off", "group", "visible", "Family", "yes")
	// Ada may not choose a group whose persons do not see each other, and does not learn that there is one.
	says("no group by this name that you can choose", "right", "give-group", "ssh", "Family", "--yes")
	says("see each other", "group", "visible", "Family", "on")
	got := object(t, "group", "rename", "Family", "The family")
	if got["name"] != "The family" || got["visible"] != true || len(got["people"].([]any)) != 2 {
		t.Fatalf("got %v", got)
	}

	var people string
	testwait.Until(t, 20*time.Second, "Ada to see Bob in the group", func() bool {
		_, people, _ = run(t, "--output", "json", "right", "people")
		return strings.Contains(people, `"person":"Bob"`) && strings.Contains(people, `"groups":["The family"]`)
	})
	if strings.Contains(people, "Ada") || !strings.Contains(people, `"operator":false`) {
		t.Errorf("got %s", people)
	}
	testRequests(t, says, bob)
	says("explicit answer", "right", "give-group", "ssh", "The family")
	_, out, _ := run(t, "--output", "json", "right", "give-group", "ssh", "The family", "--yes")
	var given []map[string]any
	if err := json.Unmarshal([]byte(out), &given); err != nil || len(given) != 1 || given[0]["person"] != "Bob" || given[0]["id"] == "" {
		t.Fatalf("got %s, err %v", out, err)
	}
	says("Bob may reach ssh now, each with a right of their own.", "right", "give-group", "ssh", "The family", "--yes")
	says("no service is shared", "right", "give-group", "web", "The family", "--yes")

	says("name one member", "member", "operator")
	says("name one member", "member", "operator", "Bob", "--none")
	says("Bob counts as the operator now", "member", "operator", "Bob")
	if _, out, _ := run(t, "--output", "json", "member", "list"); strings.Count(out, `"operator":true`) != 1 {
		t.Errorf("got %s", out)
	}
	testwait.Until(t, 20*time.Second, "Ada to see the operator", func() bool {
		_, out, _ := run(t, "--output", "json", "right", "people")
		return strings.Contains(out, `"operator":true`)
	})
	says("No member counts as the operator", "member", "operator", "--none")
	says("In the group The family: Ada.", "group", "take", "The family", "Bob")
	says("The family is gone", "group", "remove", "The family")
	says("no group has the name", "group", "remove", "The family")
	testLimits(t, says)
	testMove(t, says)
}
