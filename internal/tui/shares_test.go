package tui

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeSharer is a client that keeps its shares in memory.
type fakeSharer struct {
	items     []shares.Share
	listErr   error
	changeErr error
	lists     int
	ops       []control.Operation
	check     core.Check
	reason    shares.Reason
	checkErr  error
}

func (f *fakeSharer) List(context.Context, state.Mode) ([]shares.Share, error) {
	f.lists++
	return slices.Clone(f.items), f.listErr
}

func (f *fakeSharer) Change(_ context.Context, _ state.Mode, op control.Operation, s shares.Share) error {
	f.ops = append(f.ops, op)
	if f.changeErr != nil {
		return f.changeErr
	}
	if op != control.OpAddShare {
		f.items = slices.DeleteFunc(f.items, func(o shares.Share) bool { return o.Name == s.Name })
	}
	if op != control.OpRemoveShare {
		f.items = append(f.items, s)
	}
	return nil
}

func (f *fakeSharer) Check(_ context.Context, _ state.Mode, name string) (shares.Health, error) {
	return shares.Health{Name: name, Check: f.check, Reason: f.reason}, f.checkErr
}

func sharesModel(t *testing.T, src *fakeSharer) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.shares.src = src
	settle(m, show(m, pageShares))
	return m
}

// nextValue and prevValue take the neighbour of a choice from its list.
var (
	nextValue = []any{tea.KeyEnter, tea.KeyDown, tea.KeyEnter}
	prevValue = []any{tea.KeyEnter, tea.KeyUp, tea.KeyEnter}
)

// typed presses the keys of text, or the named keys.
func typed(m *model, keys ...any) {
	for _, k := range keys {
		switch k := k.(type) {
		case []any:
			typed(m, k...)
		case string:
			for _, r := range k {
				m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		case rune:
			_, cmd := m.Update(tea.KeyPressMsg{Code: k})
			settle(m, cmd)
		}
	}
}

func twoShares() *fakeSharer {
	return &fakeSharer{items: []shares.Share{{Name: "ssh", Target: "127.0.0.1:22"}, {Name: "web", Target: "localhost:8080"}}}
}

func TestShareAService(t *testing.T) {
	src := &fakeSharer{}
	m := sharesModel(t, src)
	wantScreen(t, m, "This machine shares nothing.")
	press(m, "n")
	typed(m, "ssh", tea.KeyTab, "22", tea.KeyF2)
	if want := []shares.Share{{Name: "ssh", Target: "22"}}; !slices.Equal(src.items, want) || m.shares.form != nil {
		t.Fatalf("got %v:\n%s", src.items, ansi.Strip(m.view))
	}
	wantScreen(t, m, "ssh")

	// The same by mouse, with pasted text.
	settle(m, clickText(t, m, "share ]"))
	m.Update(tea.PasteMsg{Content: "web"})
	typed(m, tea.KeyTab)
	m.Update(tea.PasteMsg{Content: "127.0.0.1:80"})
	settle(m, clickText(t, m, "save ]"))
	if len(src.items) != 2 || src.items[1] != (shares.Share{Name: "web", Target: "127.0.0.1:80"}) {
		t.Fatalf("got %v:\n%s", src.items, ansi.Strip(m.view))
	}
}

func TestShareProblemsStayInTheForm(t *testing.T) {
	src := twoShares()
	m := sharesModel(t, src)
	press(m, "n")
	for _, c := range []struct{ name, target, want string }{
		{"SSH", "22", "This is no name"}, {"ssh", "22", "already shared under this name"},
		{"a", "x", "This is no target."}, {"a", "192.0.2.1:22", "This is no address of this machine."},
	} {
		typed(m, tea.KeyEscape)
		press(m, "n")
		typed(m, c.name, tea.KeyTab, c.target, tea.KeyF2)
		wantScreen(t, m, c.want, c.target)
	}
	if len(src.ops) != 0 {
		t.Fatalf("the client was asked for %v", src.ops)
	}

	src.changeErr = &core.Error{Code: output.CodeRuntime, Message: "disk full", NextStep: "Free some space."}
	typed(m, tea.KeyEscape)
	press(m, "n")
	typed(m, "a", tea.KeyTab, "22", tea.KeyF2)
	wantScreen(t, m, "disk full", "Free some space.")
	typed(m, tea.KeyEscape)
	if len(src.items) != 2 || m.shares.form != nil {
		t.Fatalf("got %v", src.items)
	}
}

func TestChangeAndStopSharing(t *testing.T) {
	src := twoShares()
	m := sharesModel(t, src)
	typed(m, tea.KeyDown, tea.KeyEnter)
	wantScreen(t, m, "Change the target")
	typed(m, tea.KeyBackspace, "1", tea.KeyF2)
	if len(src.items) != 2 || src.items[1] != (shares.Share{Name: "web", Target: "localhost:8081"}) {
		t.Fatalf("got %v:\n%s", src.items, ansi.Strip(m.view))
	}

	press(m, "d")
	wantScreen(t, m, "Stop sharing web?")
	typed(m, tea.KeyEscape)
	if len(src.items) != 2 {
		t.Fatal("cancel removed the share")
	}
	press(m, "d")
	typed(m, tea.KeyEnter)
	if len(src.items) != 1 || src.items[0].Name != "ssh" {
		t.Fatalf("got %v", src.items)
	}

	src.changeErr = errors.New("no answer")
	press(m, "d")
	typed(m, tea.KeyEnter)
	wantScreen(t, m, "no answer", "ssh")
}

func TestSharesAreReadEachTimeThePageOpens(t *testing.T) {
	src := twoShares()
	m := sharesModel(t, src)
	settle(m, show(m, pageStatus))
	settle(m, show(m, pageShares))
	settle(m, press(m, "R"))
	if src.lists != 3 {
		t.Fatalf("read %d times", src.lists)
	}
	src.listErr = errors.New("no answer")
	settle(m, press(m, "R"))
	wantScreen(t, m, "cannot be read: no answer")
	src.listErr = nil
	settle(m, press(m, "R"))
	wantScreen(t, m, "127.0.0.1:22")
}

func TestSharesNeedAClientToManage(t *testing.T) {
	src := twoShares()
	m := newTestModel(t, state.RoleClient)
	m.shares.src = src
	for _, c := range []struct {
		service service.Condition
		access  service.Access
		want    string
	}{{service.Stopped, "", "The client does not run."},
		{service.Running, service.Denied, "You may not manage this client."}} {
		m.infos[0].Service, m.infos[0].Access = c.service, c.access
		settle(m, show(m, pageStatus))
		settle(m, show(m, pageShares))
		press(m, "n")
		wantScreen(t, m, c.want)
	}
	if src.lists != 0 || m.shares.form != nil {
		t.Fatal("a client out of reach was asked")
	}
	infos := slices.Clone(m.infos)
	infos[0].Access = service.Manage
	_, cmd := m.Update(statusMsg{infos: infos})
	settle(m, cmd)
	wantScreen(t, m, "127.0.0.1:22")
}

func TestGoldenShares(t *testing.T) {
	for code, pref := range map[string]string{"en": uiprefs.LanguageEnglish, "de": uiprefs.LanguageGerman} {
		m := sharesModel(t, twoShares())
		m.prefs.Language = pref
		if err := m.rebuildText(); err != nil {
			t.Fatal(err)
		}
		m.refresh()
		checkGolden(t, "shares."+code, m)
		press(m, "d")
		checkGolden(t, "shares-remove."+code, m)
		typed(m, tea.KeyEscape)
		press(m, "n")
		typed(m, "ssh 2", tea.KeyTab, "22", tea.KeyF2)
		checkGolden(t, "shares-form."+code, m)
	}
}

func TestShareAPowerfulSocket(t *testing.T) {
	src := &fakeSharer{changeErr: &core.Error{Code: output.CodeConfirmationRequired, Reason: string(shares.Powerful)}}
	m := sharesModel(t, src)
	press(m, "n")
	typed(m, "docker", tea.KeyTab, "22", tea.KeyF2)
	wantScreen(t, m, "Powerful socket", "practically root")
	typed(m, tea.KeyEnter) // The default is to cancel, and the form stays.
	if len(src.ops) != 1 || m.shares.ask != nil || m.shares.form == nil {
		t.Fatalf("asked %v", src.ops)
	}
	typed(m, tea.KeyF2)
	src.changeErr = nil
	settle(m, press(m, "y"))
	if len(src.items) != 1 || !src.items[0].Confirmed || m.shares.form != nil {
		t.Fatalf("shared %v", src.items)
	}
}

func TestRefusalsOfASocketAreWorded(t *testing.T) {
	src := &fakeSharer{changeErr: &core.Error{Code: output.CodeInvalidRequest, Reason: string(shares.Denied)}}
	m := sharesModel(t, src)
	press(m, "n")
	typed(m, "run", tea.KeyTab, "22", tea.KeyF2)
	wantScreen(t, m, "may not open this socket")
}
