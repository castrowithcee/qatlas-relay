package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// startScreen runs the interface with invented data on a page of a machine with roles.
func startScreen(t testing.TB, env tuitest.Env, roles []state.Role, page kit.TabID) *tuitest.Program {
	t.Helper()
	var infos []service.RoleInfo
	if slices.Contains(roles, state.RoleClient) {
		infos = append(infos, service.RoleInfo{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}, Service: service.Running,
			Start: service.AtSignIn, Access: service.Manage, Connection: &client.Status{Phase: client.Connected, Address: testAddress,
				Relay: "Home", Person: "Ada", Code: "AAAAA-BBBBB", Machines: []client.Machine{{Name: "phone", Code: "CCCCC-DDDDD", Waiting: true}}}})
	}
	if slices.Contains(roles, state.RoleServer) {
		infos = append(infos, service.RoleInfo{Info: state.Info{Role: state.RoleServer, Mode: state.ModeSystem}, Service: service.Running,
			Start: service.AtBoot, Access: service.Manage, Server: &server.Config{Domain: "relay.example", Direct: true}})
	}
	m, err := newModel(t.TempDir(), infos, env.ColorProfile(), kit.DetectCharsetMode(env.Environ))
	if err != nil {
		t.Fatal(err)
	}
	m.prefs.Language = uiprefs.LanguageEnglish
	if env.Language == i18n.German {
		m.prefs.Language = uiprefs.LanguageGerman
	}
	m.updates.src, m.setup.src, m.join.src, m.own.src = newFakeUpdater(), &fakeSetup{}, &fakeJoiner{}, &fakeUserClient{}
	m.shares.src, m.members.src, m.rights.src, m.ports.src = twoShares(), adaAndBob(), someRights(), somePorts()
	m.mode.run = func(state.Mode) tea.Cmd { return func() tea.Msg { return switchedMsg{} } }
	if err := m.rebuildText(); err != nil {
		t.Fatal(err)
	}
	m.open(page)
	of := func(t tea.Model) *model { return t.(*model) }
	return tuitest.Start(t, m, env, tuitest.Options{
		Mouse: func(t tea.Model) *kit.MouseMap { return of(t).mouse },
		Keys:  func(t tea.Model) *kit.Keymap { return of(t).pageKeys() },
		Hints: func(t tea.Model) []kit.Hint {
			if part, _, _ := of(t).modal(); part != nil {
				return part.Hints()
			}
			return of(t).frameSpec().Footer
		},
		Input: func(t tea.Model) kit.InputFocus {
			if part, input, _ := of(t).modal(); part != nil {
				return input
			}
			return of(t).input()
		},
		Overview: func(t tea.Model) *kit.ActionOverview { return of(t).over.actions },
		Timeout:  testwait.Scaled(10 * time.Second),
		Look:     func(t tea.Model) string { return of(t).prefs.Theme + " " + of(t).prefs.Language },
	})
}

func TestScreens(t *testing.T) {
	var screens []tuitest.Screen
	for name, roles := range roleSets {
		for _, p := range pagesOf(roles) {
			screens = append(screens, tuitest.Screen{ID: name + "/" + string(p.id), Settings: p.id == pageSettings,
				Open: func(t testing.TB, env tuitest.Env) *tuitest.Program { return startScreen(t, env, roles, p.id) }})
		}
	}
	screens = append(screens, tuitest.Screen{ID: "settings/focus", Settings: true, Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
		p := startScreen(t, env, nil, pageSettings)
		p.Press("enter")
		return p
	}})
	tuitest.Check(t, tuitest.App{Screens: screens, Languages: []i18n.Lang{i18n.English, i18n.German}, Width: minWidth, Height: minHeight,
		Catalogs: catalog()})
}
