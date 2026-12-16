package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// header is the first line of the screen behind the name.
func header(m *model) string {
	line, _, _ := strings.Cut(ansi.Strip(m.view), "\n")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "Qatlas Relay"), "qrelay"))
}

func clientInfo(s *client.Status) service.RoleInfo {
	i := service.RoleInfo{Info: state.Info{Role: state.RoleClient, Mode: state.ModeSystem}, Start: service.AtBoot, Service: service.Running}
	if s != nil {
		i.Access, i.Connection = service.Manage, s
	}
	return i
}

func TestHeaderShowsWhatWaitsForThePerson(t *testing.T) {
	stopped := clientInfo(nil)
	stopped.Service = service.Stopped
	byHand := service.RoleInfo{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}, Start: service.ByHand, Service: service.Stopped}
	server := service.RoleInfo{Info: state.Info{Role: state.RoleServer, Mode: state.ModeSystem}, Service: service.Running}
	failed := server
	failed.Service = service.Failed
	problem := &client.Problem{Reason: client.Unreachable}
	for name, c := range map[string]struct {
		info  service.RoleInfo
		want  string
		leads kit.TabID
	}{
		"connected":           {clientInfo(&client.Status{Phase: client.Connected}), "", ""},
		"no relay":            {clientInfo(&client.Status{Phase: client.Unset}), "", ""},
		"first connection":    {clientInfo(&client.Status{Phase: client.Connecting}), "", ""},
		"not mine":            {clientInfo(nil), "", ""},
		"started by hand":     {byHand, "", ""},
		"waits":               {clientInfo(&client.Status{Phase: client.Waiting, Problem: problem}), "client not connected", pageStatus},
		"tries again":         {clientInfo(&client.Status{Phase: client.Connecting, Problem: problem}), "client not connected", pageStatus},
		"stopped":             {stopped, "client not connected", pageStatus},
		"removed":             {clientInfo(&client.Status{Phase: client.Removed}), "removed from the relay", pageStatus},
		"new machine":         {clientInfo(&client.Status{Phase: client.Connected, Machines: []client.Machine{{Waiting: true}}}), "new machine waits", pageStatus},
		"server runs":         {server, "", ""},
		"server does not run": {failed, "server does not run", pageOperation},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t)
			m.Update(statusMsg{infos: []service.RoleInfo{c.info}})
			show(m, pageSettings)
			got := strings.TrimSpace(strings.TrimSuffix(header(m), "v0.1.0"))
			if !strings.HasSuffix(got, c.want) || c.want == "" && got != "" {
				t.Fatalf("the header shows %q", header(m))
			}
			if c.want == "" {
				return
			}
			clickText(t, m, c.want)
			if m.page != c.leads {
				t.Fatalf("the state leads to %s", m.page)
			}
		})
	}
}

func TestHeaderFitsANarrowTerminal(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	m.updates.newest = "v0.2.0"
	m.Update(statusMsg{infos: []service.RoleInfo{clientInfo(&client.Status{Phase: client.Removed})}})
	m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	if got := header(m); !strings.Contains(got, "removed") || !strings.HasSuffix(got, "v0.1.0") {
		t.Fatalf("the header shows %q", got)
	}
}

func TestReleaseCheckRunsOnceADay(t *testing.T) {
	src := newFakeUpdater()
	m := newTestModel(t, state.RoleClient)
	m.updates.src = src
	settle(m, m.Init())
	settle(m, m.checkRelease())
	if src.finds != 1 {
		t.Fatalf("looked %d times", src.finds)
	}
	m.refresh()
	if got := header(m); got != "v0.2.0 available  v0.1.0" {
		t.Fatalf("the header shows %q", got)
	}
	m.updates.checked = time.Now().Add(-checkEvery)
	_, cmd := m.Update(statusMsg{infos: m.infos})
	settle(m, cmd)
	if src.finds != 2 {
		t.Fatalf("looked %d times after a day", src.finds)
	}
}

func TestReleaseCheckCanBeSwitchedOff(t *testing.T) {
	src := newFakeUpdater()
	m := newTestModel(t)
	m.updates.src, m.prefs.ReleaseCheck = src, false
	settle(m, m.Init())
	_, cmd := m.Update(statusMsg{})
	settle(m, cmd)
	if src.finds != 0 || header(m) != "v0.1.0" {
		t.Fatalf("looked %d times, the header shows %q", src.finds, header(m))
	}
	// Switched on again, it looks at once.
	if err := m.rebuildSettings(); err != nil {
		t.Fatal(err)
	}
	show(m, pageSettings)
	choose(t, m, uiprefs.FieldReleaseCheck, string(uiprefs.ChoiceOn))
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyF2})
	settle(m, cmd)
	if src.finds != 1 {
		t.Fatalf("looked %d times after it was switched on", src.finds)
	}
}

func TestReleaseCheckFailsSilently(t *testing.T) {
	for _, err := range []error{errors.New("no network"), selfupdate.ErrDevelopmentBuild} {
		src := newFakeUpdater()
		src.findErr = err
		m := newTestModel(t)
		m.updates.src = src
		settle(m, m.Init())
		if m.refresh(); m.message != nil || header(m) != "v0.1.0" {
			t.Fatalf("message %+v, the header shows %q", m.message, header(m))
		}
	}
}

func TestUpdateFromAnyPage(t *testing.T) {
	for _, page := range []kit.TabID{startPage, pageSettings} {
		src := newFakeUpdater()
		m := newTestModel(t)
		m.updates.src = src
		show(m, page)
		settle(m, press(m, "U"))
		wantScreen(t, m, "Install version v0.2.0?")
		if len(src.installed) != 0 {
			t.Fatal("installed without an answer")
		}
		settle(m, enter(m))
		if len(src.installed) != 1 {
			t.Fatalf("installed %v", src.installed)
		}
		wantScreen(t, m, "Version v0.2.0 is installed.", "restart qrelay")
		settle(m, press(m, "U"))
		if len(src.installed) != 1 || src.finds != 1 {
			t.Fatal("the old program looks for an update again")
		}
		show(m, startPage)
		wantScreen(t, m, "start qrelay again to use it")
	}
}

func TestUpdateTellsWhyItOffersNothing(t *testing.T) {
	for want, src := range map[string]*fakeUpdater{
		"This is the newest version.":                  {entries: []selfupdate.Entry{{Version: "v0.1.0", Current: true}}},
		"The releases cannot be read: no net":          {findErr: errors.New("no net")},
		"A development build cannot update":            {findErr: selfupdate.ErrDevelopmentBuild},
		"Another qrelay was installed in the meantime": {replaced: true},
	} {
		m := newTestModel(t, state.RoleClient)
		m.updates.src = src
		m.Update(m.loadStatus(func(context.Context) ([]service.RoleInfo, error) { return m.infos, nil }))
		if strings.Contains(header(m), "restart qrelay") != src.replaced {
			t.Fatalf("%s: the header shows %q", want, header(m))
		}
		settle(m, press(m, "U"))
		wantScreen(t, m, want)
		if m.updates.ask != nil {
			t.Fatal("a question without a release")
		}
	}
}

// The answer may come while somebody types, whose next enter must not install anything.
func TestFoundReleaseDoesNotInterrupt(t *testing.T) {
	m := newTestModel(t)
	find := press(m, "U")
	wantScreen(t, m, "Looking for releases")
	press(m, "j")
	settle(m, find)
	if m.updates.ask != nil || m.join.form == nil {
		t.Fatal("the question came up over the form")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	wantScreen(t, m, "A newer version is available: v0.2.0")
}

func TestUnfinishedUpdateTellsOnEveryPage(t *testing.T) {
	src := newFakeUpdater()
	src.installErr = &update.Unfinished{Transitions: errors.New("step x")}
	m := newTestModel(t)
	m.updates.src = src
	settle(m, press(m, "U"))
	settle(m, enter(m))
	wantScreen(t, m, "v0.2.0 is installed", "step x")
}
