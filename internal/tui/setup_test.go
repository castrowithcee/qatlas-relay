package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeSetup plans a route of Caddy and remembers what was confirmed.
type fakeSetup struct {
	check, fail error
	noProxy     bool // none runs on the machine
	taken       bool // another program keeps the proxy from port 443
	applied     []string
	exported    []string
}

func (f *fakeSetup) Check() error { return f.check }

func (f *fakeSetup) Prepare(_ context.Context, r setup.Request) (setup.Plan, error) {
	if f.noProxy && r.Install == "" {
		return setup.Plan{}, &proxy.NoneError{Reason: &core.Error{Message: "none runs"}}
	}
	if f.taken {
		return setup.Plan{}, &proxy.NoneError{Reason: &core.Error{Message: "in use by other on 127.0.0.2:443", NextStep: "Stop it."}, Taken: true}
	}
	config := server.DefaultConfig()
	config.Domain = r.Domain
	if r.Import != nil {
		config.Domain = r.Import.Domain
		return setup.Plan{Config: config, Import: r.Import, Replaces: r.Replace, Route: proxy.Plan{Proxy: proxy.Proxy{Kind: proxy.Caddy}}}, nil
	}
	if r.Direct {
		config.Direct = true
		return setup.Plan{Config: config, Stops: &proxy.Stopped{Kind: proxy.Caddy, Unit: "caddy.service"}}, nil
	}
	if r.Install != "" {
		return setup.Plan{Config: config, Route: proxy.Plan{Proxy: proxy.Proxy{Kind: r.Install},
			Install: &proxy.Installation{Kind: r.Install, Version: "v3.0.0", Source: "https://example.org/releases/v3.0.0"},
			Changes: []proxy.Change{{Path: "/etc/traefik/traefik.yml", After: []byte("providers: {}\n")}}}}, nil
	}
	return setup.Plan{Config: config, Route: proxy.Plan{Proxy: proxy.Proxy{Kind: proxy.Caddy}, Changes: []proxy.Change{
		{Path: "/etc/caddy/qrelay.caddy", After: []byte(r.Domain + " {\n\treverse_proxy 127.0.0.1:4480\n}\n")},
	}}}, nil
}

func (f *fakeSetup) Export(_ context.Context, mode state.Mode, path, password string) error {
	f.exported = append(f.exported, string(mode)+" "+path+" "+password)
	return f.fail
}

func (f *fakeSetup) Open(_ context.Context, path, password string) (*server.Backup, error) {
	if password != "right password" {
		return nil, &core.Error{Message: "the password does not open this export", NextStep: "Use the right one."}
	}
	return &server.Backup{About: server.About{Relay: "Home", Domain: "moved.example", Created: testExpiry}}, nil
}

func (f *fakeSetup) Apply(_ context.Context, p setup.Plan, confirmed bool) (setup.Result, error) {
	if !confirmed {
		return setup.Result{}, errors.New("not confirmed")
	}
	f.applied = append(f.applied, p.Config.Domain)
	return setup.Result{Address: "https://" + p.Config.Domain}, f.fail
}

func TestGoldenServerIsSetUpOnlyAfterTheQuestion(t *testing.T) {
	for _, lang := range []struct{ code, pref string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		m := newTestModel(t)
		src := &fakeSetup{}
		m.setup.src, m.prefs.Language = src, lang.pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		press(m, "s")
		for _, r := range "relay.example" {
			press(m, string(r))
		}
		settle(m, enter(m))
		if m.setup.ask == nil || len(src.applied) != 0 {
			t.Fatalf("no question, applied %v:\n%s", src.applied, ansi.Strip(m.view))
		}
		checkGolden(t, "setup-ask."+lang.code, m)

		// Going back changes nothing.
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.setup.dialog() != nil || len(src.applied) != 0 {
			t.Fatalf("applied %v", src.applied)
		}

		config := server.DefaultConfig()
		config.Domain, config.Route = "relay.example", &proxy.Record{Kind: proxy.Caddy}
		m.load = func(context.Context) ([]service.RoleInfo, error) {
			return []service.RoleInfo{{Info: state.Info{Role: state.RoleServer, Mode: state.ModeSystem}, Service: service.Running, Server: &config}}, nil
		}
		plan, _ := src.Prepare(t.Context(), setup.Request{Domain: "relay.example"})
		m.Update(planMsg{plan: plan})
		cmd := enter(m)
		if !m.setup.applying || isQuit(press(m, "q")) {
			t.Fatal("quitting cuts the setup off")
		}
		m.setup.quit = false
		settle(m, cmd)
		if len(src.applied) != 1 {
			t.Fatalf("applied %v", src.applied)
		}
		m.page = "server-operation"
		m.refresh()
		checkGolden(t, "setup-done."+lang.code, m)
	}
}

func TestGoldenAProxyIsInstalledWhereNoneRuns(t *testing.T) {
	for _, lang := range []struct{ code, pref string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		m := newTestModel(t)
		src := &fakeSetup{noProxy: true}
		m.setup.src, m.prefs.Language = src, lang.pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		press(m, "s")
		for _, r := range "relay.example" {
			press(m, string(r))
		}
		settle(m, enter(m))
		checkGolden(t, "setup-choice."+lang.code, m)
		if enter(m) != nil || m.setup.choice == nil {
			t.Fatal("enter chooses a proxy")
		}
		settle(m, press(m, "x"))
		if len(src.applied) != 0 {
			t.Fatalf("applied %v before the question", src.applied)
		}
		checkGolden(t, "setup-install."+lang.code, m)
		settle(m, enter(m))
		if len(src.applied) != 1 || src.applied[0] != "relay.example" {
			t.Fatalf("applied %v", src.applied)
		}
	}
}

func TestGoldenAServerSwitchesItsWay(t *testing.T) {
	for _, lang := range []struct{ code, pref string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		m := newTestModel(t)
		src := &fakeSetup{}
		m.setup.src, m.prefs.Language = src, lang.pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		config := server.DefaultConfig()
		config.Domain, config.Route = "relay.example", &proxy.Record{Kind: proxy.Caddy}
		m.infos = []service.RoleInfo{{Info: state.Info{Role: state.RoleServer, Mode: state.ModeSystem}, Service: service.Running, Server: &config}}
		m.page = "server-operation"
		m.startSetup()
		settle(m, enter(m)) // the domain stays
		checkGolden(t, "setup-switch."+lang.code, m)
		settle(m, press(m, "b"))
		checkGolden(t, "setup-direct."+lang.code, m)
		config.Direct, config.Route = true, nil
		infos := m.infos
		m.load = func(context.Context) ([]service.RoleInfo, error) { return infos, nil }
		settle(m, enter(m))
		if len(src.applied) != 1 || src.applied[0] != "relay.example" {
			t.Fatalf("applied %v", src.applied)
		}
		if text := m.operationText(infos[0]); !strings.Contains(text, "Let's Encrypt") {
			t.Fatalf("the page says %q", text)
		}
	}
}

func TestSetupTellsWhatToDo(t *testing.T) {
	m := newTestModel(t)
	refusal := &core.Error{Message: "needs rights", NextStep: "Use sudo."}
	m.setup.src = &fakeSetup{check: refusal}
	press(m, "s")
	if m.setup.dialog() != nil || !strings.Contains(m.view, "needs rights") || !strings.Contains(m.view, "Use sudo.") {
		t.Fatalf("the refusal is missing:\n%s", ansi.Strip(m.view))
	}

	// Where another program has the port, no installation is offered: it would be refused.
	m.setup.src = &fakeSetup{taken: true}
	press(m, "s")
	for _, r := range "relay.example" {
		press(m, string(r))
	}
	settle(m, enter(m))
	if m.setup.dialog() != nil || !strings.Contains(m.view, "127.0.0.2:443") || !strings.Contains(m.view, "Stop it.") {
		t.Fatalf("the program with the port is missing:\n%s", ansi.Strip(m.view))
	}
}
