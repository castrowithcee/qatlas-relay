package tui

import (
	"cmp"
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
	Check(ctx context.Context, mode state.Mode, name string) (shares.Health, error)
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

func (clientShares) Check(ctx context.Context, mode state.Mode, name string) (shares.Health, error) {
	list, err := control.CheckShares(ctx, service.DialClient(mode), name)
	if err != nil || len(list) != 1 {
		return shares.Health{}, cmp.Or(err, errors.New("the client gave no result"))
	}
	return list[0], nil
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

	form *formWindow
	old  string // the name of the share the form changes; empty for a new one
	busy bool   // a change is on its way

	ask   *dialogWindow // a question about the share in asked: whether to remove it or to share it at all
	asked shares.Share

	checks serviceChecks
}

// managedClient is the client the person manages here: the first that answers them.
func (m *model) managedClient() (state.Mode, bool) { return m.managed(state.RoleClient) }

func (m *model) managed(role state.Role) (state.Mode, bool) {
	for _, i := range m.infos {
		if i.Role == role && i.Access == service.Manage {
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
	var items []kit.ListItem
	for _, s := range p.items {
		items = append(items, kit.ListItem{ID: kit.ItemID(s.Name), Cells: []string{s.Name, s.Target}})
	}
	list, err := m.newList(p.list, textSharesNone, items, textShareName, textShareTarget)
	if err != nil {
		return err
	}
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
		if msg.err == nil {
			var keys []string
			for _, s := range msg.items {
				keys = append(keys, shareKey(s))
			}
			p.checks.keep(keys)
		}
		if err := m.rebuildShares(); err != nil {
			m.fail(err)
		}
	case shareChangedMsg:
		p.busy, p.read = false, false
		refused, _ := errors.AsType[*core.Error](msg.err)
		switch {
		case refused != nil && refused.Reason == string(shares.Powerful):
			m.askPowerful(msg.share)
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
	form, err := m.newForm(winShare, kit.FormSpec{
		Title: title, Creates: s.Name == "",
		Fields: []kit.FormField{name, {ID: fieldTarget, Kind: kit.FieldText, Label: textShareTarget, Hint: textShareTargetHint,
			Value: kit.FormValue{Text: s.Target}}},
		Keys:    formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: kit.TextKeySave, Primary: true}, {Action: actBack, Label: textCancel}},
	})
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

// shareProblems are the refusals that the form words itself, with the field each is about. The client's answer names
// its reason as well as the check here.
var shareProblems = map[shares.Reason]struct {
	field kit.FieldID
	cause kit.TextID
}{
	shares.BadName:     {fieldName, textShareBadName},
	shares.BadTarget:   {fieldTarget, textShareBadTarget},
	shares.Elsewhere:   {fieldTarget, textShareElsewhere},
	shares.NotAbsolute: {fieldTarget, textShareNotAbsolute},
	shares.NoSockets:   {fieldTarget, textShareNoSockets},
	shares.Missing:     {fieldTarget, textShareMissing},
	shares.NotSocket:   {fieldTarget, textShareNotSocket},
	shares.Denied:      {fieldTarget, textShareDenied},
	shares.Unanswered:  {fieldTarget, textShareUnanswered},
	shares.OtherOwner:  {fieldTarget, textShareOtherOwner},
}

// shareProblem words a refusal and names the field it is about, whose hint then says what to enter.
func (m *model) shareProblem(err error) kit.FormProblem {
	if e, ok := errors.AsType[*core.Error](err); ok {
		if p, ok := shareProblems[shares.Reason(e.Reason)]; ok {
			return kit.FormProblem{Field: p.field, Cause: m.text.Lookup(p.cause)}
		}
	}
	return problemOf(err)
}

func problemOf(err error) kit.FormProblem {
	problem := kit.FormProblem{Cause: err.Error()}
	if e, ok := errors.AsType[*core.Error](err); ok {
		problem.NextStep = e.NextStep
	}
	return problem
}

func (m *model) askRemoval(s shares.Share) {
	m.askShare(winShareRemove, s, kit.DialogSpec{
		Title:       textShareRemoveTitle,
		Question:    m.text.Lookup(textShareRemoveAsk, s.Name),
		Consequence: m.text.Lookup(textShareRemoveEffect),
		Answers:     []kit.Answer{{Action: actEnter, Label: textShareRemove}, {Action: actBack, Label: textCancel}},
		Default:     actEnter,
		Keys:        kit.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown},
	})
}

// askPowerful asks over the form before a socket is shared that gives practically root.
func (m *model) askPowerful(s shares.Share) {
	m.askShare(winShareConfirm, s, kit.DialogSpec{
		Title:       textSharePowerfulTitle,
		Question:    m.text.Lookup(textSharePowerfulAsk, s.Target),
		Consequence: m.text.Lookup(textSharePowerfulEffect),
		Answers:     []kit.Answer{{Action: actConfirm, Label: textSharePowerful}, {Action: actBack, Label: textCancel}},
		Default:     actBack,
		Keys:        dialogKeys(),
	})
}

func (m *model) askShare(id windowID, s shares.Share, spec kit.DialogSpec) {
	spec.CloseOutside = actBack
	ask, err := m.newDialog(id, spec)
	if err != nil {
		m.fail(err)
		return
	}
	m.shares.ask, m.shares.asked = ask, s
}

func (m *model) answerShare(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actEnter && answer != actConfirm && answer != actBack {
		return nil
	}
	p := &m.shares
	id := p.ask.window()
	p.ask = nil
	switch {
	case answer == actBack:
		return nil
	case id == winShareRemove:
		return m.changeShare(control.OpRemoveShare, p.asked)
	}
	s := p.asked
	s.Confirmed = true
	op := control.OpAddShare
	if p.old != "" {
		op = control.OpChangeShare
	}
	return m.changeShare(op, s)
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
	return append(append(hints, m.checkHint()...), reload)
}

// sharesText is the sentence above the list, or instead of it.
func (m *model) sharesText() string {
	text := m.text.Lookup(textClientShares)
	p := &m.shares
	if _, ok := m.managedClient(); !ok {
		return text + "\n\n" + m.noClientText()
	}
	if p.known && p.err != nil {
		return text + "\n\n" + m.text.Lookup(textSharesFailed, p.err.Error())
	}
	return text + m.checkText()
}

// noClientText is why the person manages no client here.
func (m *model) noClientText() string {
	for _, i := range m.infos {
		switch {
		case i.Role != state.RoleClient:
		case i.Access == service.Denied:
			return m.deniedText(state.RoleClient)
		case i.Mode == state.ModeUser:
		case i.Service == service.Running && i.Err != nil:
			return m.text.Lookup(textSharesFailed, i.Err.Error())
		}
	}
	return m.text.Lookup(textSharesNoClient)
}
