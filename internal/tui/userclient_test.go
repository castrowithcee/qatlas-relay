package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeUserClient counts what it was asked for.
type fakeUserClient struct {
	installs, removals int
	err                error
}

func (f *fakeUserClient) Install(context.Context) error { f.installs++; return f.err }
func (f *fakeUserClient) Remove(context.Context) error  { f.removals++; return f.err }

// withUserClient is the status page of the client of the signed-in user.
func withUserClient(t *testing.T, language string, src userClientSource, start service.Start, running bool) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.prefs.Language = language
	if err := m.rebuildText(); err != nil {
		t.Fatal(err)
	}
	m.own.src = src
	info := service.RoleInfo{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}, Start: start, Service: service.Stopped}
	if running {
		info.Service, info.Access = service.Running, service.Manage
		info.Connection = &client.Status{Phase: client.Connected, Address: testAddress, Relay: "Home"}
	}
	m.Update(statusMsg{infos: []service.RoleInfo{info}})
	return m
}

func TestStartAndStopTheClientOfTheUser(t *testing.T) {
	src := &fakeUserClient{err: errors.New("no service manager")}
	m := withUserClient(t, uiprefs.LanguageEnglish, src, service.ByHand, false)
	settle(m, press(m, "s"))
	wantScreen(t, m, "no service manager")
	src.err = nil
	settle(m, press(m, "s"))
	wantScreen(t, m, "The client runs and starts whenever you sign in.")
	if src.installs != 2 || src.removals != 0 {
		t.Fatalf("got %+v", src)
	}

	m = withUserClient(t, uiprefs.LanguageEnglish, src, service.AtSignIn, true)
	settle(m, press(m, "s")) // it runs already
	press(m, "S")
	typed(m, tea.KeyEnter)
	if m.own.ask != nil || src.removals != 0 {
		t.Fatal("enter stopped the client")
	}
	press(m, "S")
	settle(m, press(m, "y"))
	wantScreen(t, m, "does not start any more")
	if src.installs != 2 || src.removals != 1 {
		t.Fatalf("got %+v", src)
	}
}

func TestAServiceOfTheSystemStays(t *testing.T) {
	src := &fakeUserClient{}
	m := newTestModel(t, state.RoleClient)
	m.own.src = src
	press(m, "s")
	press(m, "S")
	if src.installs != 0 || m.own.ask != nil {
		t.Fatal("the key changes a client that is a service of the system")
	}
}

func TestGoldenUserClient(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		checkGolden(t, "user-client-stopped."+code, withUserClient(t, pref, &fakeUserClient{}, service.ByHand, false))
		m := withUserClient(t, pref, &fakeUserClient{}, service.AtSignIn, true)
		checkGolden(t, "user-client."+code, m)
		press(m, "S")
		checkGolden(t, "user-client-stop."+code, m)
	}
}
