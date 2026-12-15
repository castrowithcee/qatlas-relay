package tui

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/archtest"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// The size of every test screen; goldens never depend on the real terminal.
const (
	testWidth  = 80
	testHeight = 24
)

var roleSets = map[string][]state.Role{
	"none":   nil,
	"client": {state.RoleClient},
	"server": {state.RoleServer},
	"both":   {state.RoleClient, state.RoleServer},
}

func modelIn(t *testing.T, dir string, roles []state.Role) *model {
	t.Helper()
	var infos []service.RoleInfo
	for _, r := range roles {
		infos = append(infos, service.RoleInfo{Info: state.Info{Role: r, Mode: state.ModeSystem}, Service: service.Running,
			Access: map[state.Role]service.Access{state.RoleClient: service.Manage}[r]})
	}
	m, err := newModel(dir, infos, kit.ProfileNone, kit.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	m.updates.src, m.setup.src, m.join.src = newFakeUpdater(), &fakeSetup{}, &fakeJoiner{}
	m.Update(tea.WindowSizeMsg{Width: testWidth, Height: testHeight})
	return m
}

func newTestModel(t *testing.T, roles ...state.Role) *model {
	t.Helper()
	return modelIn(t, t.TempDir(), roles)
}

func press(m *model, key string) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg{Code: rune(key[0]), Text: key})
	return cmd
}

// clickText clicks the first place on the screen that shows text.
func clickText(t *testing.T, m *model, text string) tea.Cmd {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			_, cmd := m.Update(tea.MouseClickMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft})
			return cmd
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, ansi.Strip(m.view))
	return nil
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestCatalogIsComplete(t *testing.T) {
	if err := archtest.CheckCatalog(os.DirFS("."), ".", catalog()); err != nil {
		t.Fatal(err)
	}
}

func TestFramePassesChecks(t *testing.T) {
	for name, roles := range roleSets {
		if err := kit.CheckFrame(newTestModel(t, roles...).frameSpec()); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPagesFollowTheRoles(t *testing.T) {
	for name, roles := range roleSets {
		m := newTestModel(t, roles...)
		want := len(pagesOf(roles))
		seen := map[state.Role]int{}
		for _, p := range m.shown {
			seen[p.role]++
		}
		total := 0
		if len(roles) == 0 {
			roles = []state.Role{""}
		}
		for _, r := range roles {
			if seen[r] == 0 {
				t.Errorf("%s: no page of the role %q", name, r)
			}
			total += seen[r]
		}
		if total != want || len(m.shown) != want {
			t.Errorf("%s: pages of other roles are shown: %v", name, pageIDs(m.shown))
		}
	}
}

// onPage checks that the page is open and its text is on the screen.
func onPage(t *testing.T, m *model, p page) {
	t.Helper()
	first := "v0.1.0" // the installed version, for the pages of the updates
	if p.text != "" {
		first, _, _ = strings.Cut(m.text.Lookup(p.text), " ")
	}
	if m.page != p.id || !strings.Contains(ansi.Strip(m.view), m.text.Lookup(p.title)) || !strings.Contains(m.view, first) {
		t.Fatalf("want page %s, got %s:\n%s", p.id, m.page, ansi.Strip(m.view))
	}
}

func TestEveryPageOpensByKey(t *testing.T) {
	for _, roles := range roleSets {
		m := newTestModel(t, roles...)
		for i, p := range m.shown {
			press(m, strconv.Itoa((i+1)%10))
			onPage(t, m, p)
		}
		for _, p := range m.shown {
			m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
			onPage(t, m, p)
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		onPage(t, m, m.shown[len(m.shown)-1])
	}
}

func TestEveryPageOpensByClick(t *testing.T) {
	for _, lang := range []string{uiprefs.LanguageEnglish, uiprefs.LanguageGerman} {
		m := newTestModel(t, roleSets["both"]...)
		m.prefs.Language = lang
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		// Backwards, so that every click has to change the page and the role.
		for i := len(m.shown) - 1; i >= 0; i-- {
			p := m.shown[i]
			if area, title := areaOf(p); area != m.frameSpec().ActiveArea {
				clickText(t, m, m.text.Lookup(title))
			}
			clickText(t, m, m.text.Lookup(p.title))
			onPage(t, m, p)
		}
	}
}

func TestFunctionsRunByClick(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	clickText(t, m, "language: English")
	if !strings.Contains(m.view, "Sprache: Deutsch") {
		t.Fatalf("the language did not change:\n%s", ansi.Strip(m.view))
	}
	before := m.prefs.Theme
	clickText(t, m, "Farben wechseln")
	if m.prefs.Theme == before {
		t.Fatal("the theme did not change")
	}
	clickText(t, m, "Hilfe")
	if m.help == nil {
		t.Fatal("the help did not open")
	}
	clickText(t, m, "Schließen")
	if m.help != nil {
		t.Fatal("the help did not close")
	}
	if !isQuit(clickText(t, m, "Beenden")) {
		t.Fatal("quit did nothing")
	}
}

func TestHelpOpensAndClosesByKey(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: testWidth, Height: testHeight}, {Width: minWidth, Height: minHeight}} {
		m := newTestModel(t, state.RoleServer)
		m.Update(size)
		press(m, "?")
		if m.help == nil {
			t.Fatal("the help did not open")
		}
		// The pages behind the open help are out of reach.
		press(m, "2")
		if m.page != m.shown[0].id {
			t.Fatal("a key reached the page behind the help")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.help != nil {
			t.Fatal("back did not close the help")
		}
	}
}

func TestSettingsSurviveANewRole(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "relay")
	m := modelIn(t, dir, nil)
	press(m, "l")
	press(m, "t")
	if m.message != nil {
		t.Fatalf("saving failed: %s", m.message.Text)
	}
	again := modelIn(t, dir, []state.Role{state.RoleClient})
	if again.prefs.Language != uiprefs.LanguageGerman || again.prefs.Theme != m.prefs.Theme || again.prefs.Theme == kit.ThemeTerminal {
		t.Fatalf("the settings were not kept: %+v", again.prefs)
	}
	if again.message != nil || again.page != "client-status" {
		t.Fatalf("page %s, message %+v", again.page, again.message)
	}
}

func TestSmallTerminal(t *testing.T) {
	m := newTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})
	if !strings.Contains(m.view, "too small") {
		t.Fatalf("got %q", m.view)
	}
	if !isQuit(press(m, "q")) {
		t.Fatal("quit did nothing")
	}
}

func TestRolesOf(t *testing.T) {
	// Two modes of one role count once.
	infos := []service.RoleInfo{{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}},
		{Info: state.Info{Role: state.RoleClient, Mode: state.ModeSystem}}}
	if roles := rolesOf(infos); len(roles) != 1 || roles[0] != state.RoleClient {
		t.Fatalf("roles %v", roles)
	}
}

func TestServiceFollowsTheMachine(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	if !strings.Contains(m.view, "System service: running") {
		t.Fatalf("the service is not on the status page:\n%s", ansi.Strip(m.view))
	}
	m.load = func(context.Context) ([]service.RoleInfo, error) { return nil, nil }
	info := service.RoleInfo{Info: state.Info{Role: state.RoleClient, Mode: state.ModeSystem}, Service: service.Failed}
	if _, cmd := m.Update(statusMsg{infos: []service.RoleInfo{info}}); cmd == nil {
		t.Fatal("the next look at the status is missing")
	}
	if !strings.Contains(m.view, "System service: failed") {
		t.Fatalf("the status did not change:\n%s", ansi.Strip(m.view))
	}
	group, _ := control.Access(state.RoleClient)
	for access, want := range map[service.Access]string{service.Manage: "You may manage", service.Denied: "members of the group " + group} {
		info.Access = access
		if m.Update(statusMsg{infos: []service.RoleInfo{info}}); !strings.Contains(m.view, want) {
			t.Fatalf("%s: %q is missing:\n%s", access, want, ansi.Strip(m.view))
		}
	}
	m.Update(statusMsg{infos: []service.RoleInfo{{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}}}})
	if strings.Contains(m.view, "System service") {
		t.Fatalf("a client of the user shows a service:\n%s", ansi.Strip(m.view))
	}
}
