package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	ownCode = "AAAAA-BBBBB-CCCCC-DDDDD-EEEEE"
	newCode = "FFFFF-GGGGG-HHHHH-IIIII-JJJJJ"
)

// fakeJoiner remembers what it was asked for.
type fakeJoiner struct {
	mode    state.Mode
	request control.JoinRequest
	joined  client.Joined
	idle    error // why the client does not run after the join
	err     error
	waiting []client.AccessRequest
	decided []string
	left    []bool // whether the person left with all machines
}

func (f *fakeJoiner) Join(_ context.Context, mode state.Mode, r control.JoinRequest) (service.Joined, error) {
	f.mode, f.request = mode, r
	return service.Joined{Joined: f.joined, Idle: f.idle}, f.err
}

func (f *fakeJoiner) Waiting(context.Context, state.Mode, service.Joined) ([]client.AccessRequest, error) {
	return f.waiting, nil
}

func (f *fakeJoiner) Decide(_ context.Context, _ state.Mode, op control.Operation, code string) error {
	f.decided = append(f.decided, string(op)+" "+code)
	return f.err
}

func (f *fakeJoiner) Leave(_ context.Context, mode state.Mode, person bool) (service.Left, error) {
	f.left = append(f.left, person)
	return service.Left{Mode: mode, Stays: f.idle != nil}, f.err
}

func TestJoinNamesWaitingRequests(t *testing.T) {
	m := newTestModel(t)
	m.join.src = &fakeJoiner{joined: client.Joined{Address: testAddress}, waiting: []client.AccessRequest{
		{Service: "ssh\nforged", Reason: "Backups", For: client.Party{Name: "Ada"}}}}
	press(m, "j")
	typed(m, invitationText(t), tea.KeyF2)
	wantScreen(t, m, "wait for your answer: 1", "ssh forged for Ada  Backups")
}

func invitationText(t *testing.T) string {
	t.Helper()
	key, err := protocol.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	text, err := protocol.Invite{Address: testAddress, ServerKey: key.Public(), Secret: protocol.InviteSecret{1}}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return "sh -c 'qrelay join " + text + "'"
}

func TestJoinFromTheStartPage(t *testing.T) {
	src := &fakeJoiner{joined: client.Joined{Address: testAddress, Code: ownCode, Unconfirmed: true}, idle: errors.New("no service manager")}
	m := newTestModel(t)
	m.join.src = src
	press(m, "j")
	typed(m, "qrelay1.abc", tea.KeyF2)
	wantScreen(t, m, "This is no complete invitation.")
	typed(m, tea.KeyEscape)

	text := invitationText(t)
	src.err = &core.Error{Code: output.CodeNotFound, Message: "no", NextStep: "x"}
	press(m, "j")
	m.Update(tea.PasteMsg{Content: text})
	typed(m, tea.KeyF2)
	wantScreen(t, m, "does not accept this invitation", "once and only for some time")
	src.err = nil
	typed(m, tea.KeyF2)
	if src.mode != state.ModeUser || src.request.Invitation != text || src.request.Name == "" || m.join.form != nil {
		t.Fatalf("got %+v", src)
	}
	wantScreen(t, m, "belongs to the relay at "+testAddress, "no service manager", ownCode)
}

func TestOnlyAClientWithoutARelayJoins(t *testing.T) {
	for phase, want := range map[client.Phase]bool{client.Unset: true, client.Removed: true, client.Connected: false, client.Waiting: false} {
		m := withConnection(t, uiprefs.LanguageEnglish, client.Status{Phase: phase})
		m.join.src = &fakeJoiner{}
		press(m, "j")
		if got := m.join.form != nil; got != want {
			t.Errorf("%s: the form opens: %v", phase, got)
		}
	}
	stopped := newTestModel(t, state.RoleClient)
	stopped.Update(statusMsg{infos: []service.RoleInfo{{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}}}})
	wantScreen(t, stopped, "The client does not answer.")
}

func waitingStatus() client.Status {
	return client.Status{Phase: client.Connected, Address: testAddress, Relay: "Home", Person: "Ada", Code: ownCode, Machines: []client.Machine{
		{Name: "laptop", Code: ownCode, This: true, Online: true}, {Name: "phone", Code: newCode, Waiting: true}}}
}

func TestDecideAboutANewMachine(t *testing.T) {
	src := &fakeJoiner{}
	m := withConnection(t, uiprefs.LanguageEnglish, waitingStatus())
	m.join.src = src
	wantScreen(t, m, "The new machine phone", newCode)
	press(m, "N")
	typed(m, tea.KeyEnter)
	if m.join.ask == nil || len(src.decided) != 0 {
		t.Fatal("enter answered the question")
	}
	typed(m, tea.KeyEscape)
	press(m, "N")
	settle(m, press(m, "y"))
	wantScreen(t, m, "The machine is confirmed.")
	press(m, "N")
	settle(m, press(m, "x"))
	wantScreen(t, m, "rejected")
	if len(src.decided) != 2 || src.decided[0] != "confirm "+newCode || src.decided[1] != "reject "+newCode {
		t.Fatalf("got %q", src.decided)
	}
}

func TestGoldenJoin(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := withConnection(t, pref, waitingStatus())
		checkGolden(t, "machine-waiting."+code, m)
		press(m, "N")
		checkGolden(t, "machine-check."+code, m)
		checkGolden(t, "machine-unconfirmed."+code, withConnection(t, pref, client.Status{Phase: client.Connected, Address: testAddress,
			Relay: "Home", Person: "Ada", Code: ownCode, Unconfirmed: true}))

		m = withConnection(t, pref, client.Status{Phase: client.Unset})
		m.join.src = &fakeJoiner{}
		press(m, "j")
		// The name is the one of this machine.
		typed(m, "qrelay1.example", tea.KeyTab)
		for range 80 {
			typed(m, tea.KeyBackspace)
		}
		typed(m, "laptop")
		checkGolden(t, "join-form."+code, m)
	}
}
