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

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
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
	m.updates.src, m.setup.src, m.join.src, m.own.src = newFakeUpdater(), &fakeSetup{}, &fakeJoiner{}, &fakeUserClient{linger: "loginctl disable-linger 1000"}
	m.shares.src, m.members.src, m.rights.src, m.ports.src = twoShares(), screenServer(), screenRights(), somePorts()
	m.live.src, m.live.history.src, m.requests.src = someLive(), someHistory(true), someRequests()
	m.now = func() time.Time { return time.Date(2026, 5, 4, 10, 20, 30, 0, time.Local) }
	// A toast stands still and asks for no drawing, so two pictures of one screen are alike.
	m.clock, m.ticking = m.now, true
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
		Overview: func(t tea.Model) *kit.ActionOverview {
			if a := of(t).over.actions; a != nil {
				return a.ActionOverview
			}
			return nil
		},
		Timeout: testwait.Scaled(10 * time.Second),
		Look:    func(t tea.Model) string { return of(t).prefs.Theme + " " + of(t).prefs.Language },
	})
}

// screenServer and screenRights hold something for every question of their pages.
func screenServer() *fakeInviter {
	src := adaAndBob()
	src.groups = []server.Group{{Name: "Family", People: []string{"Ada"}}}
	src.rights = []server.Right{{ID: "aaaaaaaa", Service: "ssh", Owner: "Ada", OwnerMachine: "laptop", Person: "Bob"}}
	return src
}

func screenRights() *fakeRighter {
	src := someRights()
	src.rights.Groups = []client.Group{{Name: "Family", People: []client.Party{{Name: "Ada", Code: ownCode}, {Name: "Bob", Code: newCode}}}}
	return src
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

func TestWindowScreens(t *testing.T) {
	var screens []tuitest.Screen
	for _, w := range openWindows() {
		screens = append(screens, tuitest.Screen{ID: w.id.String(), Window: true, Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
			return w.start(t, env)
		}})
	}
	tuitest.Check(t, tuitest.App{Screens: screens, Languages: []i18n.Lang{i18n.English, i18n.German}, Width: minWidth, Height: minHeight,
		Catalogs: catalog()})
}

// openWindow says how a person opens a window: the page, the roles of the machine and the keys.
type openWindow struct {
	id    windowID
	roles []state.Role
	page  kit.TabID
	keys  []string
}

func (w openWindow) start(t testing.TB, env tuitest.Env) *tuitest.Program {
	t.Helper()
	p := startScreen(t, env, w.roles, w.page)
	if w.id == winRightUsers || w.id == winRightUsersJoin {
		m := p.Model().(*model)
		m.infos[0].Mode = state.ModeSystem // only a service of the system has local users
	}
	if w.id == winHistoryOn {
		p.Model().(*model).live.history.src = someHistory(false)
	}
	p.Press(w.keys...)
	if w.id == winShareConfirm { // the client's refusal asks, and a form cannot be saved on the smallest screen
		p.Send(shareChangedMsg{shares.Share{Name: "docker", Target: "/var/run/docker.sock"},
			&core.Error{Reason: string(shares.Powerful)}})
	}
	if w.id == winRequestPowerful { // likewise
		p.Send(answeredMsg{&core.Error{Reason: string(shares.Powerful)}})
	}
	part, _, _ := p.Model().(*model).modal()
	if o, ok := part.(window); !ok || o.window() != w.id {
		t.Fatalf("the keys %v open %T instead of %s", w.keys, part, w.id)
	}
	return p
}

func openWindows() []openWindow {
	client, server := []state.Role{state.RoleClient}, []state.Role{state.RoleServer}
	return []openWindow{
		{winActions, client, pageShares, []string{"k"}}, {winCommands, client, pageShares, []string{":"}}, {winMenu, client, pageShares, []string{"m"}},
		{winSetupDomain, server, pageOperation, []string{"u"}}, {winSetupWay, server, pageOperation, []string{"u", "enter"}},
		{winSetupPlan, server, pageOperation, []string{"u", "enter", "p"}}, {winMove, server, pageOperation, []string{"M"}},
		{winJoin, nil, startPage, []string{"j"}}, {winMachine, client, pageStatus, []string{"N"}}, {winClientStop, client, pageStatus, []string{"S"}},
		{winClientBoot, client, pageStatus, []string{"a"}}, {winClientLinger, client, pageStatus, []string{"S", "y"}},
		{winMode, client, pageStatus, []string{"w"}}, {winLeave, client, pageStatus, []string{"L"}},
		{winUpdate, client, pageClientUpdates, []string{"enter"}},
		{winShare, client, pageShares, []string{"n"}}, {winShareRemove, client, pageShares, []string{"d"}},
		{winShareConfirm, client, pageShares, []string{"n"}},
		{winRightGive, client, pageRights, []string{"n"}}, {winRightGroup, client, pageRights, []string{"n", "tab", "enter", "down", "enter", "f2"}},
		{winRightRevoke, client, pageRights, []string{"d"}}, {winRightCode, client, pageRights, []string{"enter"}}, {winContact, client, pageRights, []string{"c"}},
		{winRightUsers, client, pageRights, []string{"down", "e"}}, {winRightUsersJoin, client, pageRights, []string{"down", "e", "b", "o", "b", "f2"}},
		{winRequestAsk, client, pageRequests, []string{"n"}}, {winRequestConfirm, client, pageRequests, []string{"enter"}},
		{winRequestGrant, client, pageRequests, []string{"enter", "enter", "down", "enter", "f2"}}, {winRequestPowerful, client, pageRequests, []string{"enter"}},
		{winRequestEnd, client, pageRequests, []string{"d"}}, {winRequestShow, client, pageRequests, []string{"down", "enter"}},
		{winPort, client, pagePorts, []string{"n"}}, {winPortClose, client, pagePorts, []string{"d"}},
		{winInvite, server, pageInvites, []string{"n"}}, {winInviteCommands, server, pageInvites, []string{"n", "E", "v", "e", "f2"}},
		{winInviteWithdraw, server, pageInvites, []string{"n", "E", "v", "e", "f2", "esc", "d"}},
		{winMemberRemove, server, pageMembers, []string{"d"}}, {winMemberRightEnd, server, pageMembers, []string{"enter", "d"}},
		{winOperator, server, pageMembers, []string{"o"}},
		{winLimit, server, pageMembers, []string{"l"}}, {winLimitAll, server, pageMembers, []string{"L"}},
		{winGroup, server, pageGroups, []string{"n"}}, {winGroupRemove, server, pageGroups, []string{"d"}},
		{winHistoryOn, server, pageConnections, []string{"h", "w"}}, {winHistoryDelete, server, pageConnections, []string{"h", "d"}},
		{winHistoryKeep, server, pageConnections, []string{"h", "K"}}, {winHistoryFilter, server, pageConnections, []string{"h", "f"}},
		{winHistoryShorten, server, pageConnections, []string{"h", "K", "backspace", "backspace", "7", "f2"}},
	}
}

// Each window opens, is checked by TestWindowScreens and has the help page that names it, also from a text field.
func TestHelpOpensOnEveryWindow(t *testing.T) {
	windows := openWindows()
	for id := range windowCount {
		if !slices.ContainsFunc(windows, func(w openWindow) bool { return w.id == id }) {
			t.Errorf("no test opens the window %s", id)
		}
	}
	for _, w := range windows {
		p := w.start(t, tuitest.Env{Width: testWidth, Height: testHeight})
		m, before := p.Model().(*model), p.View()
		p.Press("f9")
		openHelpOn(t, m, w.id.String())
		p.Press("esc")
		if m.help != nil || p.View() != before {
			t.Errorf("%s: the window changed under the help", w.id)
		}
	}
}
