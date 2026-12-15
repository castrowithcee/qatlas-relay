package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pageShares kit.TabID = "client-shares"

// sharer manages the shared services of the running client of a mode; tests answer it without a client.
type sharer interface {
	List(ctx context.Context, mode state.Mode) ([]shares.Share, error)
	Change(ctx context.Context, mode state.Mode, op control.Operation, s shares.Share) error
}

// clientShares asks the client over its local channel.
type clientShares struct{}

func (clientShares) List(ctx context.Context, mode state.Mode) ([]shares.Share, error) {
	return control.Shares(ctx, service.DialClient(mode))
}

func (clientShares) Change(ctx context.Context, mode state.Mode, op control.Operation, s shares.Share) error {
	_, err := control.ChangeShare(ctx, service.DialClient(mode), op, s)
	return err
}

type (
	sharesMsg struct {
		items []shares.Share
		err   error
	}
	shareChangedMsg struct {
		share shares.Share
		err   error
	}
)

// sharesPage is the state behind the page of the shared services.
type sharesPage struct {
	src   sharer
	read  bool // the list was asked for since the page opened, the last reload or the last change
	known bool // items or err hold an answer
	items []shares.Share
	err   error
	list  *kit.List

	form *kit.Form
	old  string // the name of the share the form changes; empty for a new one
	busy bool   // a change is on its way

	ask    *kit.Dialog
	remove shares.Share
}

// managedClient is the client the person manages here: the first that answers them.
func (m *model) managedClient() (state.Mode, bool) {
	for _, i := range m.infos {
		if i.Role == state.RoleClient && i.Access == service.Manage {
			return i.Mode, true
		}
	}
	return "", false
}

// loadShares asks for the list when the page opens and after every change.
func (m *model) loadShares() tea.Cmd {
	p := &m.shares
	mode, ok := m.managedClient()
	if m.page != pageShares || p.read || p.src == nil || !ok {
		return nil
	}
	p.read = true
	src := p.src
	return func() tea.Msg {
		items, err := src.List(context.Background(), mode)
		return sharesMsg{items, err}
	}
}

// rebuildShares builds the list again for the language in force and keeps the marked share.
func (m *model) rebuildShares() error {
	p := &m.shares
	list, err := kit.NewList(kit.ListSpec{
		Columns: []kit.Column{{Title: textShareName}, {Title: textShareTarget, Flex: true}},
		Keys: kit.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack},
		Search: kit.SearchNone,
		Empty:  textSharesNone,
	}, m.keys, m.text)
	if err != nil {
		return err
	}
	var items []kit.ListItem
	for _, s := range p.items {
		items = append(items, kit.ListItem{ID: kit.ItemID(s.Name), Cells: []string{s.Name, s.Target}})
	}
	if err := list.SetItems(items); err != nil {
		return err
	}
	if p.list != nil {
		if id, ok := p.list.Selected(); ok {
			list.Select(id)
		}
	}
	list.SetFocused(true)
	p.list = list
	return nil
}

// sharesActive reports whether the page shows the list and takes its keys.
func (m *model) sharesActive() bool {
	_, ok := m.managedClient()
	return m.page == pageShares && ok && m.shares.known && m.shares.err == nil
}

func (m *model) handleShares(msg tea.Msg) {
	p := &m.shares
	switch msg := msg.(type) {
	case sharesMsg:
		p.known, p.items, p.err = true, msg.items, msg.err
		if err := m.rebuildShares(); err != nil {
			m.fail(err)
		}
	case shareChangedMsg:
		p.busy, p.read = false, false
		switch {
		case msg.err == nil:
			p.form = nil
			p.items = append(p.items, msg.share) // marks it; the list that follows replaces the items
			if err := m.rebuildShares(); err != nil {
				m.fail(err)
			}
			p.list.Select(kit.ItemID(msg.share.Name))
		case p.form != nil:
			p.form.SetProblems([]kit.FormProblem{m.shareProblem(msg.err)})
		default:
			m.fail(msg.err)
		}
	}
}

// shareAt returns the share with the name id.
func (m *model) shareAt(id kit.ItemID) (shares.Share, bool) {
	i := slices.IndexFunc(m.shares.items, func(s shares.Share) bool { return s.Name == string(id) })
	if i < 0 {
		return shares.Share{}, false
	}
	return m.shares.items[i], true
}

// sharesAction runs an action of the page; the marked share is the one it is for.
func (m *model) sharesAction(action kit.ActionID) {
	p := &m.shares
	if action == actReload {
		p.read = false
		return
	}
	if !m.sharesActive() {
		return
	}
	id, _ := p.list.Selected()
	marked, ok := m.shareAt(id)
	switch {
	case action == actNew:
		m.openShareForm(shares.Share{})
	case action == actEnter && ok:
		m.openShareForm(marked)
	case action == actDelete && ok:
		m.askRemoval(marked)
	}
}

const (
	fieldName   kit.FieldID = "name"
	fieldTarget kit.FieldID = "target"
)

// openShareForm asks for a new share, or for another target of s.
func (m *model) openShareForm(s shares.Share) {
	title := textShareNew
	name := kit.FormField{ID: fieldName, Kind: kit.FieldText, Label: textShareName, Hint: textShareNameHint}
	if s.Name != "" {
		title = textShareChange
		name = kit.FormField{ID: fieldName, Kind: kit.FieldReadOnly, Label: textShareName, Value: kit.FormValue{Text: s.Name}}
	}
	form, err := kit.NewForm(kit.FormSpec{
		Title: title,
		Fields: []kit.FormField{name, {ID: fieldTarget, Kind: kit.FieldText, Label: textShareTarget, Hint: textShareTargetHint,
			Value: kit.FormValue{Text: s.Target}}},
		Keys: kit.FormKeys{Up: actUp, Down: actDown, Next: actNext, Prev: actPrev, PageUp: actPageUp, PageDown: actPageDown,
			Left: actLeft, Right: actRight, First: actFirst, Last: actLast, Enter: actEnter, Toggle: actToggle, Save: actSave, Back: actBack},
		Buttons: []kit.FormButton{{Action: actSave, Label: kit.TextKeySave, Primary: true}, {Action: actBack, Label: textCancel}},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.shares.form, m.shares.old = form, s.Name
}

// answerForm saves or closes the form.
func (m *model) answerForm(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.shares
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		values := p.form.Values()
		s := shares.Share{Name: strings.TrimSpace(values[fieldName].Text), Target: strings.TrimSpace(values[fieldTarget].Text)}
		op := control.OpAddShare
		if p.old != "" {
			op = control.OpChangeShare
		}
		// The client checks again; checking here names the field and speaks the language of the person.
		if _, err := s.Check(); err != nil {
			p.form.SetProblems([]kit.FormProblem{m.shareProblem(err)})
			return nil
		}
		if _, taken := m.shareAt(kit.ItemID(s.Name)); taken && p.old == "" {
			p.form.SetProblems([]kit.FormProblem{{Field: fieldName, Cause: m.text.Lookup(textShareTaken),
				NextStep: m.text.Lookup(textShareTakenNext)}})
			return nil
		}
		return m.changeShare(op, s)
	}
	return nil
}

func (m *model) changeShare(op control.Operation, s shares.Share) tea.Cmd {
	p := &m.shares
	mode, _ := m.managedClient()
	p.busy = true
	src := p.src
	return func() tea.Msg { return shareChangedMsg{s, src.Change(context.Background(), mode, op, s)} }
}

// shareProblem words a refusal and names the field it is about, whose hint then says what to enter.
func (m *model) shareProblem(err error) kit.FormProblem {
	if i, ok := errors.AsType[*shares.Invalid](err); ok {
		switch i.Reason {
		case shares.BadName:
			return kit.FormProblem{Field: fieldName, Cause: m.text.Lookup(textShareBadName)}
		case shares.BadTarget:
			return kit.FormProblem{Field: fieldTarget, Cause: m.text.Lookup(textShareBadTarget)}
		case shares.Elsewhere:
			return kit.FormProblem{Field: fieldTarget, Cause: m.text.Lookup(textShareElsewhere)}
		}
	}
	problem := kit.FormProblem{Cause: err.Error()}
	if e, ok := errors.AsType[*core.Error](err); ok {
		problem.NextStep = e.NextStep
	}
	return problem
}

func (m *model) askRemoval(s shares.Share) {
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title:       textShareRemoveTitle,
		Question:    m.text.Lookup(textShareRemoveAsk, s.Name),
		Consequence: m.text.Lookup(textShareRemoveEffect),
		Answers:     []kit.Answer{{Action: actEnter, Label: textShareRemove}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack,
		Keys: kit.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.shares.ask, m.shares.remove = ask, s
}

func (m *model) answerRemoval(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actEnter && answer != actBack {
		return nil
	}
	m.shares.ask = nil
	if answer == actBack {
		return nil
	}
	return m.changeShare(control.OpRemoveShare, m.shares.remove)
}

// sharesHints are the keys of the page for the footer.
func (m *model) sharesHints() []kit.Hint {
	if _, ok := m.managedClient(); m.page != pageShares || !ok || !m.shares.known {
		return nil
	}
	reload := kit.Hint{Action: actReload, Label: kit.TextKeyReload}
	if !m.sharesActive() {
		return []kit.Hint{reload}
	}
	hints := []kit.Hint{{Action: actNew, Label: textShareAdd}}
	if len(m.shares.items) > 0 {
		hints = append(hints, kit.Hint{Action: actEnter, Label: kit.TextKeyEdit}, kit.Hint{Action: actDelete, Label: textShareRemove})
	}
	return append(hints, reload)
}

// sharesText is the sentence above the list, or instead of it.
func (m *model) sharesText() string {
	text := m.text.Lookup(textClientShares)
	p := &m.shares
	if _, ok := m.managedClient(); !ok {
		for _, i := range m.infos {
			switch {
			case i.Role != state.RoleClient:
			case i.Access == service.Denied:
				return text + "\n\n" + m.text.Lookup(textManageDenied, control.Group, control.JoinCommand)
			case i.Service == service.Running && i.Err != nil:
				return text + "\n\n" + m.text.Lookup(textSharesFailed, i.Err.Error())
			case i.Service == service.Running:
				return text + "\n\n" + m.text.Lookup(textSharesNoChannel)
			}
		}
		return text + "\n\n" + m.text.Lookup(textSharesNoClient)
	}
	if p.known && p.err != nil {
		return text + "\n\n" + m.text.Lookup(textSharesFailed, p.err.Error())
	}
	return text
}
