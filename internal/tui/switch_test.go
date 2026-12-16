package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestSwitchTheMode(t *testing.T) {
	var asked []state.Mode
	var fail error
	run := func(mode state.Mode) tea.Cmd {
		asked = append(asked, mode)
		return func() tea.Msg {
			return switchedMsg{service.Moved{Mode: mode, Program: "/own/qrelay", Another: true}, fail}
		}
	}
	own := withUserClient(t, uiprefs.LanguageEnglish, &fakeUserClient{}, service.AtSignIn, true)
	own.mode.run = run
	press(own, "w")
	typed(own, tea.KeyEnter)
	if own.mode.ask != nil || len(asked) != 0 {
		t.Fatal("enter switched the client")
	}
	press(own, "w")
	settle(own, press(own, "y"))
	wantScreen(t, own, "is a service of the system now")

	system := newTestModel(t, state.RoleClient)
	system.mode.run = run
	fail = errors.New("no rights")
	press(system, "w")
	settle(system, press(system, "y"))
	wantScreen(t, system, "no rights")
	fail = nil
	press(system, "w")
	settle(system, press(system, "y"))
	wantScreen(t, system, "runs for you now", "/own/qrelay")
	if len(asked) != 3 || asked[0] != state.ModeSystem || asked[1] != state.ModeUser || asked[2] != state.ModeUser {
		t.Fatalf("got %q", asked)
	}
}

// With both clients set up there is nothing to switch to.
func TestNoSwitchBesideAnotherClient(t *testing.T) {
	m := withUserClient(t, uiprefs.LanguageEnglish, &fakeUserClient{}, service.AtSignIn, true)
	m.mode.run = switchClient
	m.infos = append(m.infos, service.RoleInfo{Info: state.Info{Role: state.RoleClient, Mode: state.ModeSystem}, Service: service.Running})
	if press(m, "w"); m.mode.ask != nil {
		t.Fatal("the switch is offered")
	}
}

func TestGoldenSwitch(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := withUserClient(t, pref, &fakeUserClient{}, service.AtSignIn, true)
		m.mode.run = switchClient
		press(m, "w")
		checkGolden(t, "switch-system."+code, m)
		m = newTestModel(t, state.RoleClient)
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.mode.run = switchClient
		press(m, "w")
		checkGolden(t, "switch-user."+code, m)
	}
}
