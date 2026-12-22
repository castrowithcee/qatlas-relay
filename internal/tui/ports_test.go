package tui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakePorter is a client that keeps its ports in memory.
type fakePorter struct {
	items       []ports.Port
	rights      []client.Right
	unavailable error
	openErr     error
	asked       []control.PortRequest
	closed      []int
	manages     bool
	check       core.Check
}

func (f *fakePorter) List(_ context.Context, _ state.Mode, manages bool) ([]ports.Port, []client.Right, error) {
	f.manages = manages
	if !manages {
		return slices.Clone(f.items), nil, nil
	}
	return slices.Clone(f.items), f.rights, nil
}

func (f *fakePorter) Open(_ context.Context, _ state.Mode, r control.PortRequest) (ports.Port, error) {
	f.asked = append(f.asked, r)
	if f.openErr != nil {
		return ports.Port{}, f.openErr
	}
	if r.Port == 0 {
		r.Port = 41000
	}
	p := ports.Port{Number: r.Port, Destination: r.Destination, User: "1000", UserName: "ada", Open: true}
	f.items = append(f.items, p)
	return p, nil
}

func (f *fakePorter) Close(_ context.Context, _ state.Mode, number int) error {
	f.closed = append(f.closed, number)
	f.items = slices.DeleteFunc(f.items, func(p ports.Port) bool { return p.Number == number })
	return nil
}

func (f *fakePorter) Unavailable(state.Mode) error { return f.unavailable }

func (f *fakePorter) Check(context.Context, state.Mode, int) (core.Check, error) {
	return f.check, nil
}

func portsModel(t *testing.T, src *fakePorter, access service.Access) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.infos[0].Mode, m.infos[0].Access = state.ModeSystem, access
	m.ports.src = src
	settle(m, show(m, pagePorts))
	return m
}

func somePorts() *fakePorter {
	at := time.Date(2026, 5, 4, 10, 20, 30, 0, time.Local)
	to := func(s, machine string) client.Destination {
		return client.Destination{Service: s, Person: "Ada", Machine: machine}
	}
	return &fakePorter{
		items: []ports.Port{
			{Number: 5432, Destination: to("database", "tower"), UserName: "bob", Open: true, Refused: 3,
				Last: &ports.Refusal{At: at, Reason: ports.OtherUser, UserName: "eve", Message: "no"}},
			{Number: 8080, Destination: to("web", "tower"), UserName: "bob", Problem: "address already in use"},
			{Number: 9000, Destination: to("web", "laptop"), UserName: "bob", Open: true},
		},
		rights: []client.Right{
			{ID: "aaaaaaaa", Service: "web", Person: client.Party{Name: "Ada", Code: "PPPPP"}, Machine: &client.Party{Name: "tower", Code: "TTTTT"}},
			{ID: "bbbbbbbb", Service: "database", Person: client.Party{Name: "Ada", Code: "PPPPP"}, Machine: &client.Party{Name: "tower", Code: "TTTTT"}},
		}}
}

func TestOpenAPort(t *testing.T) {
	src := &fakePorter{rights: somePorts().rights}
	m := portsModel(t, src, service.Manage)
	wantScreen(t, m, "No port is open.")
	press(m, "n")
	typed(m, tea.KeyTab, "x", tea.KeyF2)
	wantScreen(t, m, "This is no port.")
	typed(m, tea.KeyBackspace, "8080", tea.KeyF2)
	want := control.PortRequest{Port: 8080, Destination: client.Destination{Service: "web", Person: "PPPPP", Machine: "TTTTT"}}
	if len(src.asked) != 1 || src.asked[0] != want || m.ports.form != nil {
		t.Fatalf("asked for %+v", src.asked)
	}
	wantScreen(t, m, "127.0.0.1:8080", "leads to web now")

	press(m, "d")
	typed(m, tea.KeyEnter)
	if !slices.Equal(src.closed, []int{8080}) {
		t.Fatalf("closed %v", src.closed)
	}
	wantScreen(t, m, "No port is open.")

	src.openErr = errors.New("port 22 cannot be opened")
	press(m, "n")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "port 22 cannot be opened")
}

// Who does not manage the client sees no rights, and names the service.
func TestUserOpensAPortByName(t *testing.T) {
	src := somePorts()
	src.items = nil
	m := portsModel(t, src, service.Denied)
	press(m, "n")
	typed(m, "web", tea.KeyTab, "Ada", tea.KeyTab, "tower", tea.KeyF2)
	want := control.PortRequest{Destination: client.Destination{Service: "web", Person: "Ada", Machine: "tower"}}
	if src.manages || len(src.asked) != 1 || src.asked[0] != want {
		t.Fatalf("manages %v, asked for %+v", src.manages, src.asked)
	}
	wantScreen(t, m, "127.0.0.1:41000")
}

func TestPortsTellWhatIsWrong(t *testing.T) {
	m := portsModel(t, somePorts(), service.Manage)
	wantScreen(t, m, "open, 3 refused", "127.0.0.1:5432 turned a connection away at 2026-05-04 10:20:30.", "The user eve")
	typed(m, tea.KeyDown)
	wantScreen(t, m, "127.0.0.1:8080 is not open: address already in use")

	src := somePorts()
	src.unavailable = errors.New("no ports here")
	m = portsModel(t, src, service.Manage)
	wantScreen(t, m, "Use the client for the signed-in")
	press(m, "n")
	if m.ports.form != nil || len(src.asked) != 0 {
		t.Fatal("a client that opens no ports asks for one")
	}

	src = somePorts()
	src.rights = nil
	m = portsModel(t, src, service.Manage)
	press(m, "n")
	wantScreen(t, m, "You have no right to a service")
	m = portsModel(t, somePorts(), "")
	wantScreen(t, m, "The client does not run.")
}

func TestGoldenPorts(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := portsModel(t, somePorts(), service.Manage)
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		checkGolden(t, "ports."+code, m)
		press(m, "d")
		checkGolden(t, "ports-close."+code, m)
		typed(m, tea.KeyEscape)
		press(m, "n")
		checkGolden(t, "ports-form."+code, m)
	}
}
