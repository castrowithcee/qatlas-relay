package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

var testExpiry = time.Date(2030, 1, 2, 3, 4, 0, 0, time.Local)

// fakeInviter is a server that keeps its invitations in memory.
type fakeInviter struct {
	members     []server.Member
	invitations []server.Invitation
	asked       []server.InvitationRequest // by the last invitation
	rights      []server.Right
	removed     []server.Removal
	groups      []server.Group
	changes     []server.GroupChange
	everybody   server.Limits
	limited     []server.LimitChange
	err         error
}

func (f *fakeInviter) Members(context.Context, state.Mode) ([]server.Member, error) {
	return f.members, f.err
}

func (f *fakeInviter) Invitations(context.Context, state.Mode) ([]server.Invitation, error) {
	return slices.Clone(f.invitations), f.err
}

func (f *fakeInviter) Invite(_ context.Context, _ state.Mode, r server.Request) (server.Invited, error) {
	f.asked = r.Requests
	i := server.Invitation{ID: int64(len(f.invitations) + 1), Person: r.Person, Another: r.Another, Expires: testExpiry}
	for _, q := range r.Requests {
		q.For = cmp.Or(q.For, "Ada") // the server names the operator
		i.Requests = append(i.Requests, q)
	}
	f.invitations = append(f.invitations, i)
	return server.Invited{Invitation: i, Shell: "sh -c 'qrelay join qrelay1.example'", PowerShell: "irm x | iex; qrelay join qrelay1.example"}, f.err
}

func (f *fakeInviter) Withdraw(_ context.Context, _ state.Mode, id int64) error {
	f.invitations = slices.DeleteFunc(f.invitations, func(i server.Invitation) bool { return i.ID == id })
	return f.err
}

func (f *fakeInviter) Remove(_ context.Context, _ state.Mode, r server.Removal) error {
	f.removed = append(f.removed, r)
	return f.err
}

func (f *fakeInviter) Rights(context.Context, state.Mode) ([]server.Right, error) {
	return slices.Clone(f.rights), f.err
}

func (f *fakeInviter) EndRight(_ context.Context, _ state.Mode, id string) error {
	f.rights = slices.DeleteFunc(f.rights, func(r server.Right) bool { return r.ID == id })
	return f.err
}

func ada() *fakeInviter {
	return &fakeInviter{members: []server.Member{{Person: "Ada", Code: "PPPPP-AAAAA-AAAAA-AAAAA-AAAAA", Machines: []server.MemberMachine{
		{Name: "laptop", Code: "AAAAA-BBBBB-CCCCC-DDDDD-EEEEE", Online: true},
		{Name: "phone", Code: "FFFFF-GGGGG-HHHHH-IIIII-JJJJJ", Waiting: true}}}}}
}

// membersModel opens the pages of a server that the person manages.
func membersModel(t *testing.T, src *fakeInviter, page kit.TabID) *model {
	t.Helper()
	m := newTestModel(t, state.RoleServer)
	m.members.src = src
	m.infos[0].Access = service.Manage
	settle(m, show(m, pageOperation))
	settle(m, show(m, page))
	return m
}

func TestInviteSomebody(t *testing.T) {
	src := ada()
	m := membersModel(t, src, pageMembers)
	wantScreen(t, m, "Ada", "laptop", "connected", "waiting", "AAAAA-BBBBB-CCCCC-DDDDD-EEEEE")

	press(m, "n")
	typed(m, "Ada", tea.KeyF2)
	wantScreen(t, m, "A member has this name already.")
	typed(m, tea.KeyEscape)
	press(m, "n")
	typed(m, "Bob", tea.KeyTab, tea.KeyRight, tea.KeyF2)
	wantScreen(t, m, "No member has this name.")
	typed(m, tea.KeyEscape)
	press(m, "n")
	typed(m, "Bob", tea.KeyF2)
	wantScreen(t, m, "Send one of these commands to Bob.", "qrelay1.example")
	for key, want := range map[string]string{"c": "sh -c 'qrelay join qrelay1.example'", "w": "irm x | iex; qrelay join qrelay1.example"} {
		if got := copied(press(m, key)); got != want {
			t.Errorf("%s copies %q", key, got)
		}
		wantScreen(t, m, "Handed to the terminal")
	}
	typed(m, tea.KeyEscape)
	if strings.Contains(m.view, "qrelay1.") || m.members.invited.Shell != "" {
		t.Fatal("the command outlives its dialog")
	}

	settle(m, show(m, pageInvites))
	wantScreen(t, m, "Bob", "a new person", "2030-01-02 03:04")
	press(m, "d")
	wantScreen(t, m, "Withdraw the invitation for Bob?")
	typed(m, tea.KeyEnter)
	if len(src.invitations) != 0 {
		t.Fatalf("got %+v", src.invitations)
	}
	wantScreen(t, m, "No invitation is open.")
}

func TestInviteWithRequests(t *testing.T) {
	src := ada()
	m := membersModel(t, src, pageInvites)

	press(m, "n")
	typed(m, "Bob", tea.KeyTab, tea.KeyTab, "ssh, web", tea.KeyTab, "Backups", tea.KeyF2)
	wantScreen(t, m, "No member is the operator yet.")
	typed(m, tea.KeyRight, tea.KeyF2)
	wantScreen(t, m, "Send one of these commands to Bob.")
	want := []server.InvitationRequest{{For: "Ada", Service: "ssh", Reason: "Backups"}, {For: "Ada", Service: "web", Reason: "Backups"}}
	if !slices.Equal(src.asked, want) {
		t.Fatalf("got %+v", src.asked)
	}
	typed(m, tea.KeyEscape)
	settle(m, show(m, pageInvites))
	wantScreen(t, m, "ssh, web", "The marked invitation asks for:", "web for Ada  Backups")

	src.members[0].Operator = true
	m = membersModel(t, src, pageMembers)
	press(m, "n")
	typed(m, "Eve", tea.KeyTab, tea.KeyTab, "ssh", tea.KeyF2)
	if len(src.asked) != 1 || src.asked[0].For != "" {
		t.Fatalf("got %+v", src.asked)
	}
}

// copied is the text that cmd hands to the clipboard.
func copied(cmd tea.Cmd) string {
	if cmd == nil {
		return ""
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			if got := copied(c); got != "" {
				return got
			}
		}
	default:
		return fmt.Sprint(msg) // the message of the clipboard is a string with a type of its own
	}
	return ""
}

func TestMembersNeedAServerToManage(t *testing.T) {
	m := newTestModel(t, state.RoleServer)
	m.members.src = ada()
	for access, want := range map[service.Access]string{"": "The server does not run.", service.Denied: "sudo usermod -aG qrelay-server"} {
		m.infos[0].Access = access
		settle(m, show(m, pageInvites))
		settle(m, show(m, pageMembers))
		press(m, "n")
		wantScreen(t, m, want)
	}
	if m.members.known || m.members.form != nil {
		t.Fatal("a server out of reach was asked")
	}
	src := ada()
	src.err = errors.New("no answer")
	m = membersModel(t, src, pageMembers)
	wantScreen(t, m, "cannot be read: no answer")
	src.err = nil
	settle(m, press(m, "R"))
	wantScreen(t, m, "laptop")
}

func TestGoldenMembers(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		src := ada()
		src.invitations = []server.Invitation{{ID: 1, Person: "Ada", Another: true, Expires: testExpiry},
			{ID: 2, Person: "Eve", Expires: testExpiry, Requests: []server.InvitationRequest{{For: "Ada", Service: "ssh", Reason: "Backups"}}}}
		m := membersModel(t, src, pageMembers)
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		checkGolden(t, "members."+code, m)
		settle(m, show(m, pageInvites))
		checkGolden(t, "invitations."+code, m)
		press(m, "n")
		typed(m, "Bob")
		checkGolden(t, "invite-form."+code, m)
		typed(m, tea.KeyF2)
		checkGolden(t, "invite-made."+code, m)
		if strings.Contains(ansi.Strip(m.view), "%!") {
			t.Fatal("a text misses a value")
		}
	}
}

// Moving the mark leaves the list open; only enter goes on to the rights.
func TestMarkAnotherMember(t *testing.T) {
	m := membersModel(t, ada(), pageMembers)
	typed(m, tea.KeyDown)
	if id, _ := m.members.people.Selected(); m.showsMemberRights() || id != "FFFFF-GGGGG-HHHHH-IIIII-JJJJJ" {
		t.Fatalf("the mark is on %s, the rights show: %v", id, m.showsMemberRights())
	}
	typed(m, tea.KeyEnter)
	if !m.showsMemberRights() {
		t.Fatal("enter does not open the rights")
	}
}
