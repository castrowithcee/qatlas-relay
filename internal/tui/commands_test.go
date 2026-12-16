package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// command types a command into the command line and confirms it.
func command(m *model, name string) tea.Cmd {
	press(m, ":")
	for _, r := range name {
		press(m, string(r))
	}
	return enter(m)
}

func TestEveryPageOpensByCommandFromEveryArea(t *testing.T) {
	for name, roles := range roleSets {
		m := newTestModel(t, roles...)
		for _, from := range areasOf(m.shown) {
			for _, p := range m.shown {
				show(m, firstPage(from))
				settle(m, command(m, "go "+strings.ReplaceAll(string(p.id), "-", " ")))
				if m.page != p.id || m.over.line != nil {
					t.Fatalf("%s: from %s to %s: page %s", name, from.ID, p.id, m.page)
				}
			}
			for _, to := range areasOf(m.shown) {
				show(m, firstPage(from))
				settle(m, command(m, "go "+string(to.ID)))
				if m.page != firstPage(to) {
					t.Fatalf("%s: from %s to the area %s: page %s", name, from.ID, to.ID, m.page)
				}
			}
		}
	}
}

func TestCommandsTellWhyTheyDoNotAct(t *testing.T) {
	for _, c := range []struct {
		page          kit.TabID
		command, want string
	}{
		{pageStatus, "do check machine", "No new machine of yours waits"},
		{pageShares, "do check machine", "This acts on another page: Client ›"},
		{pageStatus, "do switch operator", "The role for this is not set up"},
		{pageStatus, "go server members", "No server is set up on this"},
		{pageStatus, "go start", "The start page shows only"},
	} {
		m := newTestModel(t, state.RoleClient)
		m.Update(tea.WindowSizeMsg{Width: 120, Height: testHeight})
		show(m, c.page)
		settle(m, command(m, c.command))
		wantScreen(t, m, c.want)
		if m.over.line == nil || m.page != c.page {
			t.Fatalf("%s: the line closed", c.command)
		}
	}
}

func TestCommandsRunWhatTheirKeysRun(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	settle(m, command(m, "do set up server"))
	if m.setup.domain == nil {
		t.Fatal("the setup did not open")
	}
	m = newTestModel(t)
	settle(m, command(m, "do update"))
	if m.updates.ask == nil {
		t.Fatal("the update was not offered")
	}
	m = newTestModel(t)
	if !settle(m, command(m, "do quit")) {
		t.Fatal("quit did nothing")
	}
	for _, d := range deeds {
		for _, id := range d.pages {
			if !slices.ContainsFunc(pages, func(p page) bool { return p.id == id }) {
				t.Errorf("%s names the page %s", d.name, id)
			}
		}
	}
}

func TestOverviewListsWhatActsNow(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: 'k', Text: "k"}, {Code: tea.KeyF4}} {
		m := newTestModel(t, state.RoleClient)
		m.Update(key)
		got := m.over.actions.Actions()
		for id, want := range map[kit.ActionID]bool{actServer: true, actUpdate: true, actQuit: true, actJoin: false, actCheck: false, actNew: false} {
			if slices.Contains(got, id) != want {
				t.Errorf("%s: listed %t", id, !want)
			}
		}
		settle(m, clickText(t, m, "set up server"))
		if m.over.actions != nil || m.setup.domain == nil {
			t.Fatal("the chosen action did not run")
		}
	}
}

func TestMenuOpensAPage(t *testing.T) {
	m := newTestModel(t, roleSets["both"]...)
	press(m, "m")
	settle(m, clickText(t, m, "Groups"))
	if m.page != pageGroups || m.over.menu != nil {
		t.Fatalf("page %s", m.page)
	}
	press(m, "m")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.page != pageGroups || m.over.menu != nil {
		t.Fatal("back did not close the menu")
	}
}

func TestGoldenOverlays(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		for name, key := range map[string]string{"actions": "k", "commands": ":", "menu": "m"} {
			m := newTestModel(t, state.RoleClient)
			m.prefs.Language = pref
			if err := m.rebuildText(); err != nil {
				t.Fatal(err)
			}
			press(m, key)
			checkGolden(t, name+"."+code, m)
		}
	}
}
