package tui

import (
	"context"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// powerfulTarget is what the fake takes for a socket that gives practically root. It is a port, because a Unix socket is
// no target under Windows.
const powerfulTarget = "2375"

// fakeRequester is a client that keeps what it was asked for.
type fakeRequester struct {
	data      requestsData
	err       error // of the list
	refuse    error // of every change
	asked     []client.AskRequest
	confirmed []client.ConfirmRequest
	shared    []shares.Share
	ended     []string
}

func (f *fakeRequester) Requests(context.Context, state.Mode) (requestsData, error) {
	return f.data, f.err
}

func (f *fakeRequester) Ask(_ context.Context, _ state.Mode, r client.AskRequest) error {
	f.asked = append(f.asked, r)
	return f.refuse
}

func (f *fakeRequester) Confirm(_ context.Context, _ state.Mode, r client.ConfirmRequest) error {
	f.confirmed = append(f.confirmed, r)
	return f.refuse
}

func (f *fakeRequester) ConfirmSharing(_ context.Context, _ state.Mode, r client.ConfirmRequest, s shares.Share) error {
	f.confirmed, f.shared = append(f.confirmed, r), append(f.shared, s)
	if !s.Confirmed && s.Target == powerfulTarget {
		return &core.Error{Message: "powerful", Reason: string(shares.Powerful)}
	}
	return f.refuse
}

func (f *fakeRequester) Decline(_ context.Context, _ state.Mode, id string) error {
	f.ended = append(f.ended, "decline "+id)
	return f.refuse
}

func (f *fakeRequester) Withdraw(_ context.Context, _ state.Mode, id string) error {
	f.ended = append(f.ended, "withdraw "+id)
	return f.refuse
}

func someRequests() *fakeRequester {
	when := time.Date(2030, 3, 4, 12, 0, 0, 0, time.Local)
	bob := client.Party{Name: "Bob", Code: newCode}
	me := client.Party{Name: "Ada", Code: ownCode, Compared: true}
	return &fakeRequester{data: requestsData{
		requests: []client.AccessRequest{
			{ID: "11111111", Incoming: true, State: "open", Asker: bob, Asked: me, For: bob, Service: "web", Reason: "to look at it", Expires: when},
			{ID: "22222222", State: "open", Asker: me, Asked: bob, For: me, Service: "ssh", Expires: when},
			{ID: "33333333", State: "declined", Asker: me, Asked: bob, For: me, Service: "files", Expires: when},
		},
		people:   []client.Person{{Party: bob}},
		services: twoShares().items,
	}}
}

func requestsModel(t *testing.T, src *fakeRequester) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.requests.src = src
	settle(m, show(m, pageRequests))
	return m
}

func TestAskForAccess(t *testing.T) {
	src := someRequests()
	m := requestsModel(t, src)
	wantScreen(t, m, "asks you", "you asked", "declined", "Bob", "03-04")
	press(m, "n")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "Say which service you want.")
	src.refuse = &core.Error{Message: client.ErrOpenAlready.Message}
	typed(m, tea.KeyEscape)
	press(m, "n")
	typed(m, tea.KeyTab, tea.KeyTab, "ssh", tea.KeyTab, "backup")
	typed(m, tea.KeyF2)
	wantScreen(t, m, "You asked this already")
	src.refuse = nil
	typed(m, tea.KeyF2)
	want := client.AskRequest{Person: newCode, Service: "ssh", Reason: "backup"}
	if len(src.asked) != 2 || src.asked[1] != want || m.requests.ask != nil {
		t.Fatalf("got %+v", src.asked)
	}
	src.data.people = nil
	settle(m, press(m, "R"))
	press(m, "n")
	wantScreen(t, m, "sees nobody to ask")
}

func TestDeclineAndWithdraw(t *testing.T) {
	src := someRequests()
	m := requestsModel(t, src)
	press(m, "d")
	wantScreen(t, m, "Decline the request of Bob for web?")
	typed(m, tea.KeyEscape)
	press(m, "d")
	typed(m, tea.KeyEnter)
	typed(m, tea.KeyDown)
	press(m, "d")
	wantScreen(t, m, "Withdraw your request to Bob for ssh?")
	typed(m, tea.KeyEnter)
	typed(m, tea.KeyDown)
	press(m, "d") // an ended one
	if want := []string{"decline 11111111", "withdraw 22222222"}; !slices.Equal(src.ended, want) || m.requests.end != nil {
		t.Fatalf("got %v", src.ended)
	}
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "Asked: Bob, not compared", newCode)
}

func TestConfirmWithASharedService(t *testing.T) {
	src := someRequests()
	m := requestsModel(t, src)
	typed(m, tea.KeyEnter)
	typed(m, tea.KeyF2)
	wantScreen(t, m, "Choose a service.")
	typed(m, tea.KeyRight, tea.KeyF2)
	wantScreen(t, m, "Right for: Bob, not compared", newCode, "Service: ssh at", "On this machine", "Let Bob reach ssh?")
	// Another person under the same entry after a reload must not be the one who gets the right.
	src.data.requests[0].For.Code = ownCode
	m.requests.read = false
	settle(m, m.loadRequests())
	typed(m, tea.KeyEnter) // the way back is the default
	if len(src.confirmed) != 0 || m.requests.grant != nil {
		t.Fatalf("got %+v", src.confirmed)
	}
	typed(m, tea.KeyF2)
	src.refuse = &core.Error{Message: "the request is gone", NextStep: "Look again."}
	settle(m, press(m, "y"))
	wantScreen(t, m, "the request is gone")
	src.refuse = nil
	typed(m, tea.KeyF2)
	settle(m, press(m, "y"))
	want := client.ConfirmRequest{ID: "11111111", Service: "ssh", For: newCode}
	if len(src.confirmed) != 2 || src.confirmed[1] != want || m.requests.answer != nil {
		t.Fatalf("got %+v", src.confirmed)
	}
}

func TestConfirmSharingAPowerfulSocket(t *testing.T) {
	src := someRequests()
	m := requestsModel(t, src)
	typed(m, tea.KeyEnter, tea.KeyRight, tea.KeyRight, tea.KeyRight, tea.KeyF2) // new, under the name of a share
	wantScreen(t, m, "This is no target.")
	src.data.services = src.data.services[:1]
	typed(m, tea.KeyEscape)
	settle(m, press(m, "R"))
	typed(m, tea.KeyEnter, tea.KeyRight, tea.KeyRight, tea.KeyTab, tea.KeyTab, powerfulTarget, tea.KeyF2)
	wantScreen(t, m, "Service: web, shared now", powerfulTarget)
	settle(m, press(m, "y"))
	if m.requests.powerful == nil || src.shared[0].Confirmed {
		t.Fatalf("no question of its own: %+v", src.shared)
	}
	typed(m, tea.KeyEnter) // no
	if len(src.shared) != 1 {
		t.Fatalf("got %+v", src.shared)
	}
	typed(m, tea.KeyF2)
	settle(m, press(m, "y"))
	settle(m, press(m, "y"))
	want := shares.Share{Name: "web", Target: powerfulTarget, Confirmed: true}
	if len(src.shared) != 3 || src.shared[2] != want || src.confirmed[2].Service != "web" || m.requests.answer != nil {
		t.Fatalf("got %+v", src.shared)
	}
}

func TestRequestsThatCannotBeAnswered(t *testing.T) {
	src := someRequests()
	src.err = &core.Error{Message: client.ErrServerNeedsUpdate.Message}
	m := requestsModel(t, src)
	wantScreen(t, m, "needs an update")
	press(m, "n")
	if m.requests.ask != nil {
		t.Fatal("an old server takes requests")
	}
	m = requestsModel(t, someRequests())
	m.Update(statusMsg{infos: []service.RoleInfo{clientInfo(&client.Status{Phase: client.Connected, Unconfirmed: true})}})
	settle(m, show(m, pageRequests))
	wantScreen(t, m, "This machine asks and answers")
	press(m, "n")
	typed(m, tea.KeyEnter)
	if m.requests.ask != nil || m.requests.answer != nil {
		t.Fatal("a machine that waits asks or answers")
	}
}

func TestHeaderLeadsToAWaitingRequest(t *testing.T) {
	m := newTestModel(t, state.RoleClient)
	m.Update(statusMsg{infos: []service.RoleInfo{clientInfo(&client.Status{Phase: client.Connected, WaitingRequests: 1})}})
	clickText(t, m, "access request waits")
	if m.page != pageRequests {
		t.Fatalf("the state leads to %s", m.page)
	}
}

func TestGoldenRequests(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		src := someRequests()
		src.data.requests[0].Service = "a very long wish for a service that goes on and on and on"
		src.data.requests[1].Asked.Suspicious = true
		m := requestsModel(t, src)
		m.Update(statusMsg{infos: []service.RoleInfo{clientInfo(&client.Status{Phase: client.Connected, WaitingRequests: 1,
			Machines: []client.Machine{{Name: "tower", Code: ownCode, This: true}}})}})
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		settle(m, show(m, pageRequests))
		checkGolden(t, "requests."+code, m)
		press(m, "n")
		checkGolden(t, "requests-ask."+code, m)
		typed(m, tea.KeyEscape, tea.KeyEnter)
		checkGolden(t, "requests-form."+code, m)
		typed(m, tea.KeyRight, tea.KeyF2)
		checkGolden(t, "requests-confirm."+code, m)
	}
}
