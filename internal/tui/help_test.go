package tui

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/helppages"
	topics "github.com/castrowithcee/qatlas-kit/helptopics"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/helptopics"
)

func TestHelpCoversEveryScreen(t *testing.T) {
	ids := screenIDs()
	for i, id := range ids {
		if id == "" || slices.Contains(ids[:i], id) {
			t.Errorf("the screen %d has the ID %q", i, id)
		}
	}
	pages, err := fs.Sub(helpFiles, "help")
	if err != nil {
		t.Fatal(err)
	}
	table := keyTable()
	if err := helppages.CheckCoverage(helppages.Coverage{Pages: pages, Screens: ids, Languages: []i18n.Lang{i18n.English, i18n.German},
		Placeholder: func(name string) bool {
			return slices.ContainsFunc(table, func(a kit.Action) bool { return string(a.ID) == name })
		}}); err != nil {
		t.Fatal(err)
	}
}

// A page points to a topic of the command line in its last line only, and to none that is missing.
func TestHelpPointsToTopicsThatExist(t *testing.T) {
	topic := regexp.MustCompile(`qrelay help (\w+)`)
	seen := 0
	err := fs.WalkDir(helpFiles, "help", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := fs.ReadFile(helpFiles, path)
		if err != nil {
			return err
		}
		lines := strings.Split(strings.TrimSpace(string(text)), "\n")
		for i, line := range lines {
			for _, found := range topic.FindAllStringSubmatch(line, -1) {
				seen++
				if i != len(lines)-1 && !strings.HasPrefix(path, "help/join/join.") {
					t.Errorf("%s names a topic before its last line", path)
				}
				if !slices.ContainsFunc(helptopics.All(), func(t topics.Topic) bool { return t.Name == found[1] }) {
					t.Errorf("%s names the topic %q", path, found[1])
				}
			}
		}
		return nil
	})
	if err != nil || seen == 0 {
		t.Fatalf("%d topics: %v", seen, err)
	}
}

// Only newDialog and newForm build a window, so each has an ID and with it a help page. The settings are a page.
func TestWindowsAreBuiltInOnePlace(t *testing.T) {
	files, err := fs.Glob(os.DirFS("."), "*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range []string{"kit.New" + "Dialog(", "kit.New" + "Form("} {
			if strings.Contains(string(text), call) && name != "windows.go" && (name != "settings.go" || strings.Count(string(text), call) > 1) {
				t.Errorf("%s calls %s: use the one of the model", name, call)
			}
		}
	}
}

// openHelpOn checks that the help stands on the page for the screen id.
func openHelpOn(t *testing.T, m *model, id string) {
	t.Helper()
	if m.help == nil {
		t.Fatalf("%s: no help:\n%s", id, ansi.Strip(m.view))
	}
	topic, name := m.help.Page()
	text, err := helpFiles.ReadFile("help/" + topic + "/" + name + ".md")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(text), "\n") {
		if list, ok := strings.CutPrefix(line, "screens: ["); ok && slices.Contains(strings.Split(strings.TrimSuffix(list, "]"), ", "), id) {
			return
		}
	}
	t.Errorf("%s: the help shows %s/%s", id, topic, name)
}

func TestHelpOpensOnEveryPage(t *testing.T) {
	for _, roles := range roleSets {
		m := newTestModel(t, roles...)
		for _, p := range m.shown {
			for _, key := range []tea.KeyPressMsg{{Code: '?', Text: "?"}, {Code: tea.KeyF9}} {
				show(m, p.id)
				m.Update(key)
				openHelpOn(t, m, string(p.id))
				typed(m, tea.KeyF9)
				if m.help != nil {
					t.Fatalf("%s: the help stays", p.id)
				}
			}
		}
	}
	m := newTestModel(t)
	show(m, pageSettings)
	typed(m, tea.KeyEnter, tea.KeyF9)
	openHelpOn(t, m, string(pageSettings))
	typed(m, tea.KeyEscape)
	if !m.settingsFocused() {
		t.Error("the help took the focus from the settings")
	}
}

func TestHelpKeepsWhatWasTyped(t *testing.T) {
	m := operationModel(t, &fakeSetup{})
	press(m, "M")
	typed(m, tea.KeyTab, "/tmp/a?k", tea.KeyTab, "secret?k", tea.KeyTab, "secret?")
	before, values := m.view, m.setup.move.Values()
	if values[fieldFile].Text != "/tmp/a?k" || values[fieldPassword].Text != "secret?k" || m.help != nil {
		t.Fatalf("got %+v", values)
	}
	for _, close := range []rune{tea.KeyEscape, tea.KeyF9} {
		typed(m, tea.KeyF9)
		openHelpOn(t, m, winMove.String())
		typed(m, tea.KeyDown, tea.KeyEnter, tea.KeyF2, close)
		after := m.setup.move.Values()
		if m.help != nil || m.view != before || after[fieldPassword].Text != "secret?k" || after[fieldAgain].Text != "secret?" || m.setup.moving {
			t.Fatalf("the form changed:\n%s", ansi.Strip(m.view))
		}
	}
}

func TestOverviewOverAWindow(t *testing.T) {
	m := newTestModel(t, state.RoleServer)
	show(m, pageOperation)
	press(m, "u")
	typed(m, "relay.example", tea.KeyF4)
	if got := m.over.actions.Actions(); slices.Contains(got, actServer) || !slices.Contains(got, actEnter) || !slices.Contains(got, actHelp) {
		t.Fatalf("got %v", got)
	}
	typed(m, tea.KeyF9)
	openHelpOn(t, m, winActions.String())
	typed(m, tea.KeyF4)
	if m.help != nil || m.over.actions == nil {
		t.Fatal("the key does not lead back to the overview")
	}
	typed(m, tea.KeyEscape)
	if m.setup.domain.Value() != "relay.example" {
		t.Fatalf("got %q", m.setup.domain.Value())
	}
	// A chosen action acts in the window as its key does.
	typed(m, tea.KeyF4, tea.KeyEscape, tea.KeyF9, tea.KeyF4)
	typed(m, tea.KeyEnter)
	if m.setup.domain != nil || m.setup.ask == nil || m.over != (overlays{}) {
		t.Fatalf("the chosen answer did not act:\n%s", ansi.Strip(m.view))
	}
}
