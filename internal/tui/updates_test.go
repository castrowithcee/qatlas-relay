package tui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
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
	off        bool
	switchErr  error
	finds      int // how often the newest release was looked for
	findErr    error
	replaced   bool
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

func (f *fakeUpdater) Replaced() bool { return f.replaced }

func (f *fakeUpdater) Find(_ context.Context, tag string) (selfupdate.Target, error) {
	if tag == "" {
		f.finds++
		if f.findErr != nil {
			return selfupdate.Target{}, f.findErr
		}
	}
	for _, e := range f.entries {
		if e.Version == tag || tag == "" && !e.Prerelease {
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

func (f *fakeUpdater) Auto() (update.Auto, error) { return update.Auto{On: !f.off}, nil }

func (f *fakeUpdater) SetAuto(on bool) error {
	if f.switchErr == nil {
		f.off = !on
	}
	return f.switchErr
}

// settle runs the commands that follow from cmd until none is left and reports whether one quits.
func settle(m *model, cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	quits := false
	switch msg := cmd().(type) {
	case nil, toastTickMsg: // a toast would be waited out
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
	settle(m, show(m, pageClientUpdates))
	return m
}

func wantScreen(t *testing.T, m *model, texts ...string) {
	t.Helper()
	screen := ansi.Strip(m.view)
	if m.toast.Active(m.clock()) { // the card of a toast wraps its sentence
		screen += "\n" + m.toast.Text
	}
	for _, text := range texts {
		if !strings.Contains(screen, text) {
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
	settle(m, show(m, pageStatus))
	settle(m, show(m, pageClientUpdates))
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

func TestSwitchAutomaticUpdates(t *testing.T) {
	src := newFakeUpdater()
	m := updatesModel(t, src)
	wantScreen(t, m, "Automatic updates: on")
	press(m, "a")
	wantScreen(t, m, "Automatic updates: off")
	settle(m, clickText(t, m, "a automatic"))
	wantScreen(t, m, "Automatic updates: on")

	src.switchErr = &core.Error{Message: "only an administrator", NextStep: "Use sudo."}
	press(m, "a")
	wantScreen(t, m, "Automatic updates: on", "only an administrator. Use sudo.")

	// The key acts on the page that shows the switch alone.
	src.switchErr = nil
	show(m, pageStatus)
	press(m, "a")
	if src.off {
		t.Fatal("switched on another page")
	}
}

// withUpdate is the first page of a role whose program has the updates a.
func withUpdate(t *testing.T, language string, role state.Role, a update.Auto) *model {
	t.Helper()
	m := newTestModel(t, role)
	m.prefs.Language = language
	if err := m.rebuildText(); err != nil {
		t.Fatal(err)
	}
	m.Update(statusMsg{infos: m.infos, autos: map[state.Mode]update.Auto{state.ModeSystem: a}})
	if role == state.RoleServer {
		show(m, pageOperation)
	}
	return m
}

func TestGoldenStatusTellsAboutAnUpdate(t *testing.T) {
	since := time.Date(2030, 1, 2, 3, 4, 0, 0, time.Local)
	record := update.Record{Available: "v0.2.0"}
	waits, failed := record, record
	waits.WaitingSince, failed.Problem = &since, "no network"
	auto := func(r update.Record, on bool) update.Auto {
		return update.Auto{Record: r, On: on, Mode: state.ModeUser, Installs: true}
	}
	for _, c := range []struct {
		auto update.Auto
		want []string
	}{
		{auto(record, true), []string{"A newer version is available: v0.2.0", "installs itself once no connection"}},
		{auto(record, false), []string{"v0.2.0", "Install it with: qrelay update"}},
		{auto(waits, true), []string{"v0.2.0", "It waits since 2030-01-02 03:04", "which cuts them: qrelay update"}},
		{auto(failed, true), []string{"failed: no network", "Install it with: qrelay update"}},
		{update.Auto{On: true, Missing: true}, []string{"is not set up"}},
	} {
		for _, role := range []state.Role{state.RoleClient, state.RoleServer} {
			wantScreen(t, withUpdate(t, uiprefs.LanguageEnglish, role, c.auto), c.want...)
		}
	}
	checkGolden(t, "status-update.en", withUpdate(t, uiprefs.LanguageEnglish, state.RoleClient, auto(waits, true)))
	checkGolden(t, "status-update.de", withUpdate(t, uiprefs.LanguageGerman, state.RoleClient, auto(waits, true)))
}

func TestNeededUpdateStandsOnEveryPage(t *testing.T) {
	for want, s := range map[string]client.Status{
		"UPDATE NEEDED: ":     {Phase: client.Waiting, Problem: &client.Problem{Reason: client.ClientTooOld, Release: "9.0.0"}},
		"UPDATE NEEDED SOON:": {Phase: client.Connected, NeededRelease: "9.0.0"},
	} {
		m := withConnection(t, uiprefs.LanguageEnglish, s)
		for _, page := range []kit.TabID{pageStatus, pageRights, pageClientUpdates} {
			show(m, page)
			wantScreen(t, m, want, "Needed: release 9.0.0")
		}
	}
	m := withConnection(t, uiprefs.LanguageEnglish, client.Status{Phase: client.Connected})
	if strings.Contains(m.view, "UPDATE NEEDED") {
		t.Fatal("a warning without a reason")
	}
}
