package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func (f *fakeInviter) Groups(context.Context, state.Mode) ([]server.Group, error) {
	return slices.Clone(f.groups), f.err
}

func (f *fakeInviter) AddGroup(_ context.Context, _ state.Mode, g server.Group) error {
	if f.err == nil {
		f.groups = append(f.groups, g)
	}
	return f.err
}

func (f *fakeInviter) ChangeGroup(_ context.Context, _ state.Mode, c server.GroupChange) error {
	f.changes = append(f.changes, c)
	return f.err
}

func (f *fakeInviter) RemoveGroup(_ context.Context, _ state.Mode, name string) error {
	f.groups = slices.DeleteFunc(f.groups, func(g server.Group) bool { return g.Name == name })
	return f.err
}

func (f *fakeInviter) SetOperator(_ context.Context, _ state.Mode, person string) error {
	f.members = slices.Clone(f.members)
	for i := range f.members {
		f.members[i].Operator = f.members[i].Person == person
	}
	return f.err
}

func adaAndBob() *fakeInviter {
	src := ada()
	src.members = append(src.members, server.Member{Person: "Bob", Code: newCode, Machines: []server.MemberMachine{{Name: "tower", Code: "KKKKK-LLLLL-MMMMM-NNNNN-OOOOO"}}})
	return src
}

func TestManageGroups(t *testing.T) {
	src := adaAndBob()
	m := membersModel(t, src, pageGroups)
	wantScreen(t, m, "Groups of members", "There is no group yet.")
	press(m, "n")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "This is no name for a group.")
	typed(m, "Family", tea.KeyTab, tea.KeyEnter, tea.KeyDown, tea.KeyEnter, tea.KeyTab, tea.KeySpace, tea.KeyF2)
	if fmt.Sprint(src.groups) != "[{Family true [Ada]}]" {
		t.Fatalf("got %v", src.groups)
	}
	wantScreen(t, m, "Family", "visible", "Ada")

	press(m, "n")
	typed(m, "Family", tea.KeyF2)
	wantScreen(t, m, "A group has this name already.")
	typed(m, tea.KeyEscape)

	// Only what the person changed goes to the server.
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "Change the group")
	typed(m, tea.KeyTab, tea.KeyTab, tea.KeySpace, tea.KeyRight, tea.KeySpace, tea.KeyF2)
	if len(src.changes) != 1 {
		t.Fatalf("got %+v\n%s", src.changes, ansi.Strip(m.view))
	}
	if c := src.changes[0]; c.Group != "Family" || c.Name != "Family" || c.Visible != nil || !slices.Equal(c.Add, []string{"Bob"}) || !slices.Equal(c.Remove, []string{"Ada"}) {
		t.Fatalf("got %+v", c)
	}
	src.err = errors.New("no answer")
	press(m, "n")
	typed(m, "Work", tea.KeyF2)
	wantScreen(t, m, "no answer")
	src.err = nil
	typed(m, tea.KeyEscape)
	settle(m, press(m, "R"))

	press(m, "d")
	wantScreen(t, m, "Remove the group Family?")
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "There is no group yet.")
}

func TestSayWhoTheOperatorIs(t *testing.T) {
	m := membersModel(t, adaAndBob(), pageMembers)
	press(m, "o")
	wantScreen(t, m, "Is Ada the operator of this relay?", "sees every member")
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "Ada (operator)")
	press(m, "o")
	wantScreen(t, m, "Is Ada not the operator any more?")
	typed(m, tea.KeyEnter)
	if strings.Contains(m.view, "(operator)") {
		t.Fatal("the operator stays")
	}
	settle(m, show(m, pageGroups))
	press(m, "o")
	if m.members.ask != nil {
		t.Fatal("the page of the groups asks about the operator")
	}
}

func withGroup() *fakeRighter {
	src := someRights()
	bob, eve := client.Party{Name: "Bob", Code: newCode, Compared: true}, client.Party{Name: "Eve", Code: ownCode, Suspicious: true}
	src.rights.People = []client.Person{{Party: bob, Operator: true}, {Party: eve}}
	src.rights.Groups = []client.Group{{Name: "Alone", People: []client.Party{}}, {Name: "Family", People: []client.Party{bob, eve}}}
	return src
}

func TestGiveAGroupRights(t *testing.T) {
	src := withGroup()
	m := rightsModel(t, src)
	press(m, "n")
	typed(m, tea.KeyTab, nextValue)
	wantScreen(t, m, "everybody in Family (2)")
	typed(m, tea.KeyTab, "Zoe", tea.KeyF2)
	wantScreen(t, m, "Leave this empty")
	typed(m, tea.KeyBackspace, tea.KeyBackspace, tea.KeyBackspace, tea.KeyTab, nextValue, tea.KeyF2)
	wantScreen(t, m, "for all machines of each person")
	typed(m, prevValue, tea.KeyF2)
	// Nobody has a right before the person saw who gets one.
	wantScreen(t, m, "Give each of these 2 persons the right to reach", "Bob, compared", "Eve, new under a known name!", newCode)
	typed(m, tea.KeyEscape)
	if len(src.asked) != 0 || m.rights.form == nil {
		t.Fatalf("got %+v", src.asked)
	}
	typed(m, tea.KeyF2, tea.KeyEnter)
	if want := []client.GiveRequest{{Service: "ssh", Person: newCode}, {Service: "ssh", Person: ownCode}}; !slices.Equal(src.asked, want) {
		t.Fatalf("got %+v", src.asked)
	}
	wantScreen(t, m, "2 persons may reach ssh now.")

	src.err = errors.New("no answer")
	press(m, "n")
	typed(m, tea.KeyTab, nextValue, tea.KeyF2, tea.KeyEnter)
	wantScreen(t, m, "Only 1 of 2 persons got the right.", "no answer")
	src.rights.Groups[1].People[0].Name = "gone"
	settle(m, press(m, "R"))
	press(m, "n")
	typed(m, tea.KeyTab, nextValue, tea.KeyF2, tea.KeyEnter)
	wantScreen(t, m, "Give a right", "no answer")
}

func TestGiveSomebodySeenARight(t *testing.T) {
	src := withGroup()
	m := rightsModel(t, src)
	press(m, "n")
	typed(m, tea.KeyTab, nextValue, nextValue)
	wantScreen(t, m, "Bob (operator)")
	typed(m, tea.KeyF2)
	if want := []client.GiveRequest{{Service: "ssh", Person: newCode}}; !slices.Equal(src.asked, want) {
		t.Fatalf("got %+v", src.asked)
	}
}

func TestGoldenGroups(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		speak := func(m *model) {
			m.prefs.Language = pref
			if err := m.rebuildText(); err != nil {
				t.Fatal(err)
			}
			m.refresh()
		}
		src := adaAndBob()
		src.members[0].Operator = true
		src.groups = []server.Group{{Name: "Customers", People: []string{}}, {Name: "Family", Visible: true, People: []string{"Ada", "Bob"}}}
		m := membersModel(t, src, pageMembers)
		speak(m)
		checkGolden(t, "members-operator."+code, m)
		press(m, "o")
		checkGolden(t, "operator-ask."+code, m)
		typed(m, tea.KeyEscape)
		settle(m, show(m, pageGroups))
		checkGolden(t, "groups."+code, m)
		typed(m, tea.KeyDown, tea.KeyEnter)
		checkGolden(t, "group-form."+code, m)
		m = rightsModel(t, withGroup())
		speak(m)
		press(m, "n")
		typed(m, tea.KeyTab, nextValue)
		checkGolden(t, "rights-to."+code, m)
		typed(m, tea.KeyF2)
		checkGolden(t, "rights-group."+code, m)
		if strings.Contains(ansi.Strip(m.view), "%!") {
			t.Fatal("a text misses a value")
		}
	}
}
