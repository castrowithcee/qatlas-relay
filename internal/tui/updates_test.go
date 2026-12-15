package tui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// fakeUpdater answers like update.Updater from fixed releases.
type fakeUpdater struct {
	entries    []selfupdate.Entry
	listErr    error
	installErr error
	installed  []string
	lists      int
}

func newFakeUpdater() *fakeUpdater {
	return &fakeUpdater{entries: []selfupdate.Entry{
		{Version: "v0.3.0-rc.1", Prerelease: true}, {Version: "v0.2.0"}, {Version: "v0.1.0", Current: true}}}
}

func (f *fakeUpdater) Installed() string { return "v0.1.0" }

func (f *fakeUpdater) List(context.Context) ([]selfupdate.Entry, error) {
	f.lists++
	return f.entries, f.listErr
}

func (f *fakeUpdater) Find(_ context.Context, tag string) (selfupdate.Target, error) {
	for _, e := range f.entries {
		if e.Version == tag {
			return selfupdate.Target{Entry: e}, nil
		}
	}
	return selfupdate.Target{}, errors.New("not found")
}

func (f *fakeUpdater) Consequences(t selfupdate.Target) selfupdate.Consequences {
	return selfupdate.Consequences{Version: t.Version, Prerelease: t.Prerelease, Older: t.Older}
}

func (f *fakeUpdater) Install(ctx context.Context, t selfupdate.Target, _ io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.installed = append(f.installed, t.Version)
	return f.installErr
}

// settle runs the commands that follow from cmd until none is left and reports whether one quits.
func settle(m *model, cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	quits := false
	switch msg := cmd().(type) {
	case nil:
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		for _, c := range msg {
			quits = settle(m, c) || quits
		}
	default:
		_, next := m.Update(msg)
		quits = settle(m, next)
	}
	return quits
}

// updatesModel opens the updates page of a client with src as the release source and reads the releases.
func updatesModel(t *testing.T, src *fakeUpdater) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.updates.src = src
	settle(m, press(m, "4"))
	return m
}

func wantScreen(t *testing.T, m *model, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(ansi.Strip(m.view), text) {
			t.Fatalf("%q is not on the screen:\n%s", text, ansi.Strip(m.view))
		}
	}
}

func enter(m *model) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	return cmd
}

func TestUpdatesAreReadOnceThePageOpens(t *testing.T) {
	src := newFakeUpdater()
	m := updatesModel(t, src)
	wantScreen(t, m, "Installed: v0.1.0", "A newer version is available: v0.2.0", "v0.3.0-rc.1")
	settle(m, press(m, "1"))
	settle(m, press(m, "4"))
	if src.lists != 1 {
		t.Fatalf("the releases were read %d times", src.lists)
	}
	settle(m, press(m, "R"))
	if src.lists != 2 {
		t.Fatalf("reload read %d times", src.lists)
	}
}

func TestUpdateInstallsTheChosenRelease(t *testing.T) {
	ways := map[string]func(*model){
		"key": func(m *model) {
			settle(m, enter(m)) // the newest stable release is marked
			wantScreen(t, m, "Install version v0.2.0?", "It replaces version v0.1.0.")
			settle(m, enter(m))
		},
		"click": func(m *model) {
			settle(m, clickText(t, m, "v0.1.0       inst"))
			settle(m, clickText(t, m, "v0.2.0       newer"))
			settle(m, clickText(t, m, "v0.2.0       newer"))
			wantScreen(t, m, "Install version v0.2.0?")
			settle(m, clickText(t, m, "install ]"))
		},
	}
	for name, choose := range ways {
		src := newFakeUpdater()
		m := updatesModel(t, src)
		choose(m)
		if len(src.installed) != 1 || src.installed[0] != "v0.2.0" {
			t.Fatalf("%s: installed %v:\n%s", name, src.installed, ansi.Strip(m.view))
		}
		wantScreen(t, m, "Version v0.2.0 is installed.")
	}
}

func TestUpdateNeedsTheAnswer(t *testing.T) {
	src := newFakeUpdater()
	m := updatesModel(t, src)
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	settle(m, enter(m))
	wantScreen(t, m, "release candidate for trying out")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	settle(m, cmd)
	if m.updates.ask != nil || len(src.installed) != 0 {
		t.Fatalf("installed %v after cancel", src.installed)
	}
	// The installed release offers nothing.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	settle(m, enter(m))
	if m.updates.ask != nil {
		t.Fatal("the installed release was offered")
	}
}

func TestUpdateFailuresShow(t *testing.T) {
	src := newFakeUpdater()
	src.listErr = selfupdate.ErrDevelopmentBuild
	wantScreen(t, updatesModel(t, src), "A development build cannot update itself")

	src.listErr = errors.New("no network")
	m := updatesModel(t, src)
	wantScreen(t, m, "no network", "Try again with R")

	src = newFakeUpdater()
	src.installErr = errors.New("bad signature")
	m = updatesModel(t, src)
	settle(m, enter(m))
	settle(m, enter(m))
	wantScreen(t, m, "bad signature", "Installed: v0.1.0")

	src.installErr = &update.Unfinished{Transitions: errors.New("step x")}
	settle(m, enter(m))
	settle(m, enter(m))
	wantScreen(t, m, "v0.2.0 is installed", "step x")
}

func TestQuitWaitsForTheInstallation(t *testing.T) {
	m := updatesModel(t, newFakeUpdater())
	settle(m, enter(m))
	install := enter(m)
	wantScreen(t, m, "installing v0.2.0")
	if settle(m, press(m, "q")) {
		t.Fatal("quit cut the installation off")
	}
	if !settle(m, install) {
		t.Fatal("the interface stayed open after the installation ended")
	}
}

func TestGoldenUpdates(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := updatesModel(t, newFakeUpdater())
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		checkGolden(t, "updates."+code, m)
		settle(m, enter(m))
		checkGolden(t, "updates-ask."+code, m)
	}
}
