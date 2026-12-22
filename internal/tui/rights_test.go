package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

var testContact = protocol.Contact{Member: protocol.MemberID{1}, Machine: protocol.MachineID{2}}.Encode()

// fakeRighter is a client that keeps its rights in memory.
type fakeRighter struct {
	rights   client.Rights
	services []shares.Share
	asked    []client.GiveRequest
	err      error
	check    core.Check
	checked  []client.Destination
}

func (f *fakeRighter) Rights(context.Context, state.Mode) (client.Rights, []shares.Share, error) {
	r := f.rights
	r.Given = slices.Clone(r.Given)
	return r, f.services, nil
}

func (f *fakeRighter) Check(_ context.Context, _ state.Mode, d client.Destination) (core.Check, error) {
	f.checked = append(f.checked, d)
	return f.check, nil
}

func (f *fakeRighter) Give(_ context.Context, _ state.Mode, r client.GiveRequest) (client.Right, error) {
	f.asked = append(f.asked, r)
	right := client.Right{ID: "cccccccc", Service: r.Service, Person: client.Party{Name: "Eve", Code: newCode}}
	if f.err == nil {
		f.rights.Given = append(f.rights.Given, right)
	}
	return right, f.err
}

func (f *fakeRighter) GiveAll(ctx context.Context, mode state.Mode, service string, people []client.Party) (int, error) {
	given := 0
	for _, p := range people {
		if f.err != nil && given > 0 || p.Name == "gone" {
			return given, f.err
		}
		f.asked = append(f.asked, client.GiveRequest{Service: service, Person: p.Code})
		given++
	}
	return given, nil
}

func (f *fakeRighter) Revoke(_ context.Context, _ state.Mode, id string) error {
	f.rights.Given = slices.DeleteFunc(f.rights.Given, func(r client.Right) bool { return r.ID == id })
	return f.err
}

func (f *fakeRighter) Compared(_ context.Context, _ state.Mode, code string) error {
	for i := range f.rights.Given {
		if p := &f.rights.Given[i].Person; p.Code == code {
			p.Compared = true
		}
	}
	return f.err
}

func (f *fakeRighter) SetUsers(_ context.Context, _ state.Mode, r client.Right, users []string) ([]client.LocalUser, error) {
	if slices.Contains(users, "nobody-here") {
		return nil, &core.Error{Code: output.CodeNotFound, Message: "this machine has no user", NextStep: "Use another."}
	}
	var out []client.LocalUser
	for _, u := range users {
		l := client.LocalUser{ID: u, Name: u}
		if u == "bob" {
			l.Join = "sudo usermod -aG qrelay-users bob"
		}
		out = append(out, l)
	}
	for i := range f.rights.Received {
		if f.rights.Received[i].ID == r.ID {
			f.rights.Received[i].LocalUsers = out
		}
	}
	return out, nil
}

func someRights() *fakeRighter {
	return &fakeRighter{services: twoShares().items, rights: client.Rights{Contact: testContact, Code: ownCode,
		Given: []client.Right{{ID: "aaaaaaaa", Service: "ssh", Person: client.Party{Name: "Bob", Code: newCode}}},
		Received: []client.Right{{ID: "bbbbbbbb", Service: "web", Person: client.Party{Name: "Ada", Code: ownCode, Compared: true},
			Machine: &client.Party{Name: "tower", Code: newCode}}}}}
}

func rightsModel(t *testing.T, src *fakeRighter) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.rights.src = src
	settle(m, show(m, pageRights))
	return m
}

func TestGiveARight(t *testing.T) {
	src := someRights()
	m := rightsModel(t, src)
	wantScreen(t, m, "given to", "Bob", "all machines", "not compared", "got from", "Ada", "tower")
	press(m, "n")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "The person is missing.")
	m.Update(tea.PasteMsg{Content: testContact[:30]})
	typed(m, tea.KeyF2)
	wantScreen(t, m, "This contact text is incomplete or changed.")
	typed(m, tea.KeyEscape)
	press(m, "n")
	typed(m, tea.KeyRight, tea.KeyTab, "Bob", tea.KeyTab, tea.KeyRight, tea.KeyF2)
	wantScreen(t, m, "Say which machine.")
	if len(src.asked) != 0 {
		t.Fatalf("the client was asked for %+v", src.asked)
	}
	typed(m, tea.KeyEscape)
	press(m, "n")
	typed(m, tea.KeyTab)
	m.Update(tea.PasteMsg{Content: testContact})
	src.err = &core.Error{Code: output.CodeNotFound, Message: "no", NextStep: "no"}
	typed(m, tea.KeyTab, tea.KeyRight, tea.KeyF2)
	wantScreen(t, m, "Ask the person for a new contact text.")
	src.err = nil
	typed(m, tea.KeyF2)
	if want := (client.GiveRequest{Service: "ssh", Person: testContact, Only: true}); len(src.asked) != 2 || src.asked[1] != want {
		t.Fatalf("got %+v", src.asked)
	}

	// The code of the person comes up at once.
	wantScreen(t, m, "Does Eve see this code too?", newCode)
	settle(m, press(m, "y"))
	if !src.rights.Given[1].Person.Compared {
		t.Fatal("the comparison is lost")
	}

	src.services = nil
	settle(m, press(m, "R"))
	press(m, "n")
	wantScreen(t, m, "Share a service first.")
}

func TestTakeARightBack(t *testing.T) {
	src := someRights()
	m := rightsModel(t, src)
	press(m, "d")
	wantScreen(t, m, "Take the right of Bob to reach ssh back?")
	typed(m, tea.KeyEscape)
	if len(src.rights.Given) != 1 {
		t.Fatal("cancel took the right")
	}
	press(m, "d")
	typed(m, tea.KeyEnter)
	if len(src.rights.Given) != 0 {
		t.Fatalf("got %+v", src.rights.Given)
	}
	// A right from somebody else is not for this machine to take.
	press(m, "d")
	if m.rights.revoke != nil {
		t.Fatal("the page offers to take a received right")
	}
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "You compared the code of Ada.", "Code of the machine tower:")
}

func TestOwnContact(t *testing.T) {
	src := someRights()
	m := rightsModel(t, src)
	press(m, "c")
	wantScreen(t, m, "Your security code", ownCode)
	if got := copied(press(m, "c")); got != testContact {
		t.Errorf("copied %q", got)
	}
	typed(m, tea.KeyEscape)
	src.rights.Contact = ""
	settle(m, press(m, "R"))
	press(m, "c")
	wantScreen(t, m, "once this machine is connected and confirmed")
}

func TestLocalUsersOfARight(t *testing.T) {
	src := someRights()
	m := rightsModel(t, src)
	press(m, "e") // a right that this machine gave
	if m.rights.users.form != nil {
		t.Fatal("a given right has local users")
	}
	typed(m, tea.KeyDown)
	if m.rights.check != nil {
		t.Fatal("moving the mark opens the right")
	}
	press(m, "e")
	typed(m, "ada, nobody-here", tea.KeyF2)
	wantScreen(t, m, "this machine has no user")
	typed(m, tea.KeyEscape)
	press(m, "e")
	typed(m, "ada,, bob ", tea.KeyF2)
	wantScreen(t, m, "not in the group", "sudo usermod -aG qrelay-users bob", "signs in again")
	typed(m, tea.KeyEscape)
	press(m, "e")
	wantScreen(t, m, "ada, bob")
	typed(m, tea.KeyEscape)
	if got := src.rights.Received[0].LocalUsers; len(got) != 2 {
		t.Fatalf("got %+v", got)
	}

	// A client of the signed-in user is for this user alone.
	for i := range m.infos {
		m.infos[i].Mode = state.ModeUser
	}
	press(m, "e")
	if m.rights.users.form != nil {
		t.Fatal("the client of a user has local users")
	}
}

func TestOperatorEndsARight(t *testing.T) {
	src := ada()
	src.rights = []server.Right{{ID: "aaaaaaaa", Service: "ssh", Owner: "Ada", OwnerMachine: "laptop", Person: "Bob"}}
	m := membersModel(t, src, pageMembers)
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "Bob", "all machines", "ssh", "Ada", "laptop")
	press(m, "n")
	if m.members.form != nil {
		t.Fatal("the operator can make a right")
	}
	press(m, "d")
	wantScreen(t, m, "Take the right of Bob to reach ssh of Ada back?")
	typed(m, tea.KeyEnter)
	if len(src.rights) != 0 {
		t.Fatalf("got %+v", src.rights)
	}
	wantScreen(t, m, "No member has a right yet.")
	typed(m, tea.KeyEscape)
	wantScreen(t, m, "The members of this relay")
}

func TestGoldenRights(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		src := someRights()
		src.rights.Given = append(src.rights.Given, client.Right{ID: "dddddddd", Service: "web", Person: client.Party{Name: "Bob", Code: ownCode, Suspicious: true},
			Machine: &client.Party{Name: "phone", Code: newCode}})
		m := rightsModel(t, src)
		speak := func(m *model) {
			m.prefs.Language = pref
			if err := m.rebuildText(); err != nil {
				t.Fatal(err)
			}
			m.refresh()
		}
		speak(m)
		checkGolden(t, "rights."+code, m)
		press(m, "c")
		checkGolden(t, "rights-contact."+code, m)
		typed(m, tea.KeyEscape, tea.KeyDown, tea.KeyEnter)
		checkGolden(t, "rights-code."+code, m)
		typed(m, tea.KeyEscape)
		press(m, "n")
		checkGolden(t, "rights-form."+code, m)

		typed(m, tea.KeyEscape, tea.KeyEnd)
		press(m, "e")
		typed(m, "bob")
		checkGolden(t, "rights-users."+code, m)
		typed(m, tea.KeyF2)
		checkGolden(t, "rights-users-join."+code, m)

		operator := ada()
		operator.rights = []server.Right{{ID: "aaaaaaaa", Service: "ssh", Owner: "Ada", OwnerMachine: "laptop", Person: "Bob", Machine: "tower"}}
		m = membersModel(t, operator, pageMembers)
		typed(m, tea.KeyEnter)
		speak(m)
		checkGolden(t, "member-rights."+code, m)
		if strings.Contains(ansi.Strip(m.view), "%!") {
			t.Fatal("a text misses a value")
		}
	}
}
