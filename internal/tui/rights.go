package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/output"
	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pageRights kit.TabID = "client-rights"

// righter manages the rights of the running client of a mode; tests answer it without a client.
type righter interface {
	// Rights returns the rights and the services that the machine shares.
	Rights(ctx context.Context, mode state.Mode) (client.Rights, []shares.Share, error)
	Give(ctx context.Context, mode state.Mode, r client.GiveRequest) (client.Right, error)
	Revoke(ctx context.Context, mode state.Mode, id string) error
	Compared(ctx context.Context, mode state.Mode, code string) error
}

// clientRights asks the client over its local channel.
type clientRights struct{}

func (clientRights) Rights(ctx context.Context, mode state.Mode) (client.Rights, []shares.Share, error) {
	rights, err := control.Rights(ctx, service.DialClient(mode))
	if err != nil {
		return rights, nil, err
	}
	services, err := control.Shares(ctx, service.DialClient(mode))
	return rights, services, err
}

func (clientRights) Give(ctx context.Context, mode state.Mode, r client.GiveRequest) (client.Right, error) {
	return control.GiveRight(ctx, service.DialClient(mode), r)
}

func (clientRights) Revoke(ctx context.Context, mode state.Mode, id string) error {
	return control.RevokeRight(ctx, service.DialClient(mode), id)
}

func (clientRights) Compared(ctx context.Context, mode state.Mode, code string) error {
	_, err := control.Compared(ctx, service.DialClient(mode), code)
	return err
}

type (
	rightsMsg struct {
		rights   client.Rights
		services []shares.Share
		err      error
	}
	givenMsg struct {
		right client.Right
		err   error
	}
	// rightChangedMsg answers a right that was taken back or a code that was compared.
	rightChangedMsg struct{ err error }
)

// rightsPage is the state behind the page of the rights.
type rightsPage struct {
	src      righter
	read     bool // the list was asked for since the page opened or something changed
	known    bool // rights or err hold an answer
	rights   client.Rights
	services []shares.Share
	err      error
	list     *kit.List

	form *kit.Form
	busy bool // a right is being given

	revoke *kit.Dialog // asks whether to take marked back
	check  *kit.Dialog // shows the security code of the other side of marked
	marked client.Right

	contact *kit.Dialog
}

// modal returns the part of the page that is open over it.
func (p *rightsPage) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case p.form != nil:
		return p.form, p.form.Input(), m.answerGive
	case p.revoke != nil:
		return p.revoke, p.revoke.Input(), m.answerRevoke
	case p.check != nil:
		return p.check, p.check.Input(), m.answerCode
	case p.contact != nil:
		return p.contact, p.contact.Input(), m.answerContact
	}
	return nil, kit.InputNavigation, nil
}

// loadRights asks for the rights when the page opens, with every look at the roles and after every change.
func (m *model) loadRights() tea.Cmd {
	p := &m.rights
	mode, ok := m.managedClient()
	if m.page != pageRights || p.read || p.src == nil || !ok {
		return nil
	}
	p.read = true
	src := p.src
	return func() tea.Msg {
		rights, services, err := src.Rights(context.Background(), mode)
		return rightsMsg{rights, services, err}
	}
}

// rebuildRights builds the list again for the language in force and keeps the marked right.
func (m *model) rebuildRights() error {
	var items []kit.ListItem
	add := func(direction kit.TextID, rights []client.Right) {
		for _, r := range rights {
			machine := m.text.Lookup(textRightAllMachines)
			if r.Machine != nil {
				machine = nameOf(*r.Machine)
			}
			items = append(items, kit.ListItem{ID: kit.ItemID(r.ID),
				Cells: []string{m.text.Lookup(direction), r.Service, nameOf(r.Person), machine, m.text.Lookup(rightState(r))}})
		}
	}
	add(textRightGiven, m.rights.rights.Given)
	add(textRightReceived, m.rights.rights.Received)
	list, err := m.newList(m.rights.list, textRightsNone, items, textRightDirection, textRightService, textMemberPerson, textMemberMachine, textMemberCode)
	if err == nil {
		m.rights.list = list
	}
	return err
}

func nameOf(p client.Party) string {
	if p.Name == "" {
		return p.Code
	}
	return p.Name
}

func rightState(r client.Right) kit.TextID {
	switch {
	case r.Person.Suspicious || r.Machine != nil && r.Machine.Suspicious:
		return textRightSuspicious
	case r.Unknown:
		return textRightUnknown
	case r.Person.Compared:
		return textRightCompared
	}
	return textRightNotCompared
}

// rightsActive reports whether the page shows the list and takes its keys.
func (m *model) rightsActive() bool {
	_, ok := m.managedClient()
	return m.page == pageRights && ok && m.rights.known && m.rights.err == nil
}

func (m *model) handleRights(msg tea.Msg) {
	p := &m.rights
	switch msg := msg.(type) {
	case rightsMsg:
		p.known, p.rights, p.services, p.err = true, msg.rights, msg.services, msg.err
		if err := m.rebuildRights(); err != nil {
			m.fail(err)
		}
	case givenMsg:
		p.busy, p.read = false, false
		switch {
		case msg.err == nil:
			p.form = nil
			m.showCode(msg.right)
		case p.form != nil:
			p.form.SetProblems([]kit.FormProblem{m.giveProblem(msg.err)})
		default:
			m.fail(msg.err)
		}
	case rightChangedMsg:
		p.read = false
		if msg.err != nil {
			m.fail(msg.err)
		}
	}
}

// rightAt returns the right with the ID id and whether this machine gave it.
func (m *model) rightAt(id kit.ItemID) (right client.Right, given, ok bool) {
	same := func(r client.Right) bool { return r.ID == string(id) }
	if i := slices.IndexFunc(m.rights.rights.Given, same); i >= 0 {
		return m.rights.rights.Given[i], true, true
	}
	if i := slices.IndexFunc(m.rights.rights.Received, same); i >= 0 {
		return m.rights.rights.Received[i], false, true
	}
	return client.Right{}, false, false
}

// rightsAction runs an action of the page; the marked right is the one it is for.
func (m *model) rightsAction(action kit.ActionID) {
	if action == actReload {
		m.rights.read = false
		return
	}
	if !m.rightsActive() {
		return
	}
	id, _ := m.rights.list.Selected()
	marked, given, ok := m.rightAt(id)
	switch {
	case action == actNew:
		m.openGiveForm()
	case action == actEnter && ok:
		m.showCode(marked)
	case action == actDelete && given:
		m.askRevoke(marked)
	}
}

const (
	fieldService kit.FieldID = "service"
	fieldScope   kit.FieldID = "scope"

	scopeAll kit.ChoiceID = "all"
	scopeOne kit.ChoiceID = "one"
)

// openGiveForm asks who may reach which service.
func (m *model) openGiveForm() {
	p := &m.rights
	if len(p.services) == 0 {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textRightNoShare)}
		return
	}
	var services []kit.Choice
	for _, s := range p.services {
		services = append(services, kit.Choice{ID: kit.ChoiceID(s.Name), Text: s.Name})
	}
	form, err := kit.NewForm(kit.FormSpec{
		Title: textRightGiveTitle,
		Fields: []kit.FormField{
			{ID: fieldService, Kind: kit.FieldChoice, Label: textRightService, Hint: textRightServiceHint, Choices: services,
				Value: kit.FormValue{Choice: services[0].ID}},
			{ID: fieldPerson, Kind: kit.FieldText, Label: textMemberPerson, Hint: textRightPersonHint},
			{ID: fieldScope, Kind: kit.FieldChoice, Label: textRightScope, Hint: textRightScopeHint, Value: kit.FormValue{Choice: scopeAll},
				Choices: []kit.Choice{{ID: scopeAll, Label: textRightAllMachines}, {ID: scopeOne, Label: textRightOneMachine}}},
			{ID: fieldMachine, Kind: kit.FieldText, Label: textMemberMachine, Hint: textRightMachineHint},
		},
		Keys:    formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textRightGive, Primary: true}, {Action: actBack, Label: textCancel}},
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	p.form = form
}

func (m *model) answerGive(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.rights
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		values := p.form.Values()
		r := client.GiveRequest{Service: string(values[fieldService].Choice), Person: strings.TrimSpace(values[fieldPerson].Text)}
		if r.Only = values[fieldScope].Choice == scopeOne; r.Only {
			r.Machine = strings.TrimSpace(values[fieldMachine].Text)
		}
		// The client checks again; checking here names the field and speaks the language of the person.
		if problem := m.recipientProblem(r); problem != nil {
			p.form.SetProblems([]kit.FormProblem{*problem})
			return nil
		}
		mode, _ := m.managedClient()
		p.busy = true
		src := p.src
		return func() tea.Msg {
			right, err := src.Give(context.Background(), mode, r)
			return givenMsg{right, err}
		}
	}
	return nil
}

func (m *model) recipientProblem(r client.GiveRequest) *kit.FormProblem {
	isContact := protocol.IsContact(r.Person)
	_, err := protocol.ParseContact(r.Person)
	switch {
	case r.Person == "":
		return &kit.FormProblem{Field: fieldPerson, Cause: m.text.Lookup(textRightNobody)}
	case isContact && err != nil:
		return &kit.FormProblem{Field: fieldPerson, Cause: m.text.Lookup(textRightDamaged)}
	case r.Only && !isContact && r.Machine == "":
		return &kit.FormProblem{Field: fieldMachine, Cause: m.text.Lookup(textRightNoMachine)}
	}
	return nil
}

// giveProblem words the refusals that people meet when they name somebody.
func (m *model) giveProblem(err error) kit.FormProblem {
	if e, ok := errors.AsType[*core.Error](err); ok && e.Code == output.CodeNotFound {
		return kit.FormProblem{Cause: m.text.Lookup(textRightNotFound), NextStep: m.text.Lookup(textRightNotFoundNext)}
	}
	return problemOf(err)
}

func (m *model) askRevoke(r client.Right) {
	ask, err := kit.NewDialog(kit.DialogSpec{
		Title: textRightRevokeTitle, Question: m.text.Lookup(textRightRevokeAsk, nameOf(r.Person), r.Service),
		Consequence: m.text.Lookup(textRightRevokeEffect),
		Answers:     []kit.Answer{{Action: actEnter, Label: textRightRevoke}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.rights.revoke, m.rights.marked = ask, r
}

func (m *model) answerRevoke(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actEnter && answer != actBack {
		return nil
	}
	m.rights.revoke = nil
	if answer == actBack {
		return nil
	}
	mode, _ := m.managedClient()
	src, id := m.rights.src, m.rights.marked.ID
	return func() tea.Msg { return rightChangedMsg{src.Revoke(context.Background(), mode, id)} }
}

// showCode shows the security code of the other side of r and asks whether it was compared. No answer is the default,
// because only the comparison tells a person from an impostor.
func (m *model) showCode(r client.Right) {
	details := []kit.DialogLine{{Prefix: "  ", Text: r.Person.Code}}
	if r.Machine != nil {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textRightMachineCode, nameOf(*r.Machine)), Style: kit.StyleHint},
			kit.DialogLine{Prefix: "  ", Text: r.Machine.Code, Style: kit.StyleHint})
	}
	if rightState(r) == textRightSuspicious {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textRightCareful), Style: kit.StyleWarn})
	}
	spec := kit.DialogSpec{
		Title: textRightCodeTitle, Question: m.text.Lookup(textRightCodeAsk, nameOf(r.Person)),
		Consequence: m.text.Lookup(textRightCodeEffect), Details: details,
		Answers: []kit.Answer{{Action: actConfirm, Label: textRightSame}, {Action: actBack, Label: textCheckLater}},
		Keys:    dialogKeys(),
	}
	if r.Person.Compared {
		spec.Notice, spec.Question, spec.Consequence = true, m.text.Lookup(textRightCodeDone, nameOf(r.Person)), ""
		spec.Answers = []kit.Answer{{Action: actBack, Label: textClose}}
	}
	dialog, err := kit.NewDialog(spec, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.rights.check, m.rights.marked = dialog, r
}

func (m *model) answerCode(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actConfirm && answer != actBack {
		return nil
	}
	m.rights.check = nil
	if answer == actBack {
		return nil
	}
	mode, _ := m.managedClient()
	src, code := m.rights.src, m.rights.marked.Person.Code
	return func() tea.Msg { return rightChangedMsg{src.Compared(context.Background(), mode, code)} }
}

// showContact shows the text that others need to give this person a right, with a note below it.
func (m *model) showContact(note string) {
	rights := m.rights.rights
	if !m.rightsActive() {
		return
	}
	if rights.Contact == "" {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textContactNone)}
		return
	}
	details := []kit.DialogLine{{Text: rights.Contact, Style: kit.StyleHint}, {Text: m.text.Lookup(textContactCode)}, {Prefix: "  ", Text: rights.Code}}
	if note != "" {
		details = append(details, kit.DialogLine{Text: note, Style: kit.StyleWarn})
	}
	dialog, err := kit.NewDialog(kit.DialogSpec{
		Title: textContactTitle, Notice: true, Question: m.text.Lookup(textContactLead), Consequence: m.text.Lookup(textContactEffect),
		Details: details, Answers: []kit.Answer{{Action: actCopy, Label: textContactCopy}, {Action: actBack, Label: textClose}},
		Keys: dialogKeys(),
	}, m.keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.rights.contact = dialog
}

func (m *model) answerContact(answer kit.ActionID, ok bool) tea.Cmd {
	switch {
	case !ok:
	case answer == actBack:
		m.rights.contact = nil
	case answer == actCopy:
		contact := m.rights.rights.Contact
		m.showContact(m.text.Lookup(kit.TextCopyHandedOver) + ". " + m.text.Lookup(textContactCopyElse))
		return tea.SetClipboard(contact)
	}
	return nil
}

// rightsHints are the keys of the page for the footer.
func (m *model) rightsHints() []kit.Hint {
	if _, ok := m.managedClient(); m.page != pageRights || !ok || !m.rights.known {
		return nil
	}
	reload := kit.Hint{Action: actReload, Label: kit.TextKeyReload}
	if !m.rightsActive() {
		return []kit.Hint{reload}
	}
	hints := []kit.Hint{{Action: actNew, Label: textRightGive}, {Action: actCopy, Label: textKeyContact}}
	if len(m.rights.rights.Given)+len(m.rights.rights.Received) > 0 {
		hints = append(hints, kit.Hint{Action: actEnter, Label: textKeyCode})
	}
	if len(m.rights.rights.Given) > 0 {
		hints = append(hints, kit.Hint{Action: actDelete, Label: textRightRevoke})
	}
	return append(hints, reload)
}

// rightsText is the sentence above the list, or instead of it.
func (m *model) rightsText() string {
	text := m.text.Lookup(textClientRights)
	if _, ok := m.managedClient(); !ok {
		return text + "\n\n" + m.noClientText()
	}
	if m.rights.known && m.rights.err != nil {
		return text + "\n\n" + m.text.Lookup(textRightsFailed, m.rights.err.Error())
	}
	return text
}
