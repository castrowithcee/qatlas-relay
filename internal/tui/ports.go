package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pagePorts kit.TabID = "client-ports"

// porter manages the ports of the running client of a mode; tests answer it without a client.
type porter interface {
	// List returns the ports and, for those who manage the client, the rights to choose from.
	List(ctx context.Context, mode state.Mode, manages bool) ([]ports.Port, []client.Right, error)
	Open(ctx context.Context, mode state.Mode, r control.PortRequest) (ports.Port, error)
	Close(ctx context.Context, mode state.Mode, number int) error
	Check(ctx context.Context, mode state.Mode, number int) (core.Check, error)
	// Unavailable is why the client of mode opens no ports, or nil.
	Unavailable(mode state.Mode) error
}

// clientPorts asks the client over the local channel that the person reaches.
type clientPorts struct{}

func (clientPorts) List(ctx context.Context, mode state.Mode, manages bool) ([]ports.Port, []client.Right, error) {
	dial := service.DialConnectingClient(mode)
	list, err := control.Ports(ctx, dial)
	if err != nil || !manages {
		return list, nil, err
	}
	rights, err := control.Rights(ctx, dial)
	return list, rights.Received, err
}

func (clientPorts) Open(ctx context.Context, mode state.Mode, r control.PortRequest) (ports.Port, error) {
	return control.OpenPort(ctx, service.DialConnectingClient(mode), r)
}

func (clientPorts) Close(ctx context.Context, mode state.Mode, number int) error {
	return control.ClosePort(ctx, service.DialConnectingClient(mode), number)
}

func (clientPorts) Check(ctx context.Context, mode state.Mode, number int) (core.Check, error) {
	return control.CheckPort(ctx, service.DialConnectingClient(mode), number)
}

func (clientPorts) Unavailable(mode state.Mode) error { return service.PortsUnavailable(mode) }

type (
	portsMsg struct {
		items  []ports.Port
		rights []client.Right
		err    error
	}
	portOpenedMsg struct {
		port ports.Port
		err  error
	}
	portClosedMsg struct{ err error }
)

// portsPage is the state behind the page of the ports.
type portsPage struct {
	src    porter
	read   bool // the list was asked for since the page opened, the last look at the roles or the last change
	known  bool // items or err hold an answer
	items  []ports.Port
	rights []client.Right // received ones, to choose a service from
	err    error
	list   *kit.List

	form    *formWindow
	offered []client.Right // what the form offers; empty where it asks for the names
	busy    bool           // a change is on its way

	ask    *dialogWindow
	marked ports.Port

	checks serviceChecks
}

// portsClient is the client whose ports the person opens: the one they manage, or else the service of the system.
func (m *model) portsClient() (mode state.Mode, manages, ok bool) {
	if mode, ok := m.managedClient(); ok {
		return mode, true, true
	}
	denied := slices.ContainsFunc(m.infos, func(i service.RoleInfo) bool {
		return i.Role == state.RoleClient && i.Mode == state.ModeSystem && i.Access == service.Denied
	})
	return state.ModeSystem, false, denied
}

func (m *model) loadPorts() tea.Cmd {
	p := &m.ports
	mode, manages, ok := m.portsClient()
	if m.page != pagePorts || p.read || p.src == nil || !ok {
		return nil
	}
	p.read = true
	src := p.src
	return func() tea.Msg {
		items, rights, err := src.List(context.Background(), mode, manages)
		return portsMsg{items, rights, err}
	}
}

// rebuildPorts builds the list again for the language in force and keeps the marked port.
func (m *model) rebuildPorts() error {
	p := &m.ports
	var items []kit.ListItem
	for _, o := range p.items {
		condition := m.text.Lookup(textPortOpen)
		switch {
		case !o.Open:
			condition = m.text.Lookup(textPortNotOpen)
		case o.Refused > 0:
			condition = m.text.Lookup(textPortRefused, o.Refused)
		}
		to := strings.Join([]string{o.Service, orCode(o.Person, o.PersonCode), orCode(o.Machine, o.MachineCode)}, " · ")
		items = append(items, kit.ListItem{ID: portID(o.Number), Cells: []string{o.Address(), o.UserName, condition, to}})
	}
	list, err := m.newList(p.list, textPortsNone, items, textPortAddress, textPortUser, textPortState, textPortTo)
	if err != nil {
		return err
	}
	p.list = list
	return nil
}

func portID(number int) kit.ItemID { return kit.ItemID(strconv.Itoa(number)) }

func orCode(name, code string) string { return nameOf(client.Party{Name: name, Code: code}) }

func (m *model) portsActive() bool {
	_, _, ok := m.portsClient()
	return m.page == pagePorts && ok && m.ports.known && m.ports.err == nil
}

func (m *model) handlePorts(msg tea.Msg) {
	p := &m.ports
	switch msg := msg.(type) {
	case portsMsg:
		p.known, p.items, p.rights, p.err = true, msg.items, msg.rights, msg.err
		if msg.err == nil {
			var keys []string
			for _, o := range msg.items {
				keys = append(keys, portKey(o))
			}
			p.checks.keep(keys)
		}
	case portOpenedMsg:
		p.busy, p.read = false, false
		switch {
		case msg.err == nil:
			p.form = nil
			p.items = append(p.items, msg.port)
			m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textPortOpened, msg.port.Address(), msg.port.Service)}
		case p.form != nil:
			p.form.SetProblems([]kit.FormProblem{problemOf(msg.err)})
		default:
			m.fail(msg.err)
		}
	case portClosedMsg:
		p.busy, p.read = false, false
		if msg.err != nil {
			m.fail(msg.err)
		}
	}
	if err := m.rebuildPorts(); err != nil {
		m.fail(err)
	}
}

// markedPort returns the marked port of the list.
func (m *model) markedPort() (ports.Port, bool) {
	if !m.portsActive() {
		return ports.Port{}, false
	}
	id, _ := m.ports.list.Selected()
	i := slices.IndexFunc(m.ports.items, func(o ports.Port) bool { return portID(o.Number) == id })
	if i < 0 {
		return ports.Port{}, false
	}
	return m.ports.items[i], true
}

func (m *model) portsAction(action kit.ActionID) {
	if action == actReload {
		m.ports.read = false
		return
	}
	if !m.portsActive() {
		return
	}
	marked, ok := m.markedPort()
	switch {
	case action == actNew:
		m.openPortForm()
	case action == actDelete && ok:
		m.askPortClose(marked)
	}
}

const (
	fieldPort  kit.FieldID = "port"
	fieldRight kit.FieldID = "right"
)

// openPortForm asks where a new port shall lead: to one of the rights, or by names where the person cannot see them.
func (m *model) openPortForm() {
	p := &m.ports
	mode, manages, _ := m.portsClient()
	if p.src.Unavailable(mode) != nil {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textPortsUnavailable)}
		return
	}
	p.offered = slices.DeleteFunc(slices.Clone(p.rights), func(r client.Right) bool { return r.Machine == nil })
	var fields []kit.FormField
	switch {
	case !manages:
		fields = []kit.FormField{{ID: fieldService, Kind: kit.FieldText, Label: textRightService, Hint: textPortServiceHint},
			{ID: fieldPerson, Kind: kit.FieldText, Label: textMemberPerson, Hint: textPortPersonHint},
			{ID: fieldMachine, Kind: kit.FieldText, Label: textMemberMachine, Hint: textPortMachineHint}}
	case len(p.offered) == 0:
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: m.text.Lookup(textPortsNoRight)}
		return
	default:
		var choices []kit.Choice
		for i, r := range p.offered {
			choices = append(choices, kit.Choice{ID: kit.ChoiceID(strconv.Itoa(i)), Text: strings.Join([]string{r.Service, nameOf(r.Person), nameOf(*r.Machine)}, " · ")})
		}
		fields = []kit.FormField{{ID: fieldRight, Kind: kit.FieldChoice, Label: textRightService, Hint: textPortRightHint, Choices: choices,
			Value: kit.FormValue{Choice: choices[0].ID}}}
	}
	form, err := m.newForm(winPort, kit.FormSpec{Title: textPortNew, Keys: formKeys(),
		Fields:  append(fields, kit.FormField{ID: fieldPort, Kind: kit.FieldText, Label: textPort, Hint: textPortHint}),
		Buttons: []kit.FormButton{{Action: actSave, Label: textPortAdd, Primary: true}, {Action: actBack, Label: textCancel}},
	})
	if err != nil {
		m.fail(err)
		return
	}
	p.form = form
}

func (m *model) answerPort(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.ports
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		r, ok := p.request()
		if !ok {
			p.form.SetProblems([]kit.FormProblem{{Field: fieldPort, Cause: m.text.Lookup(textPortBad)}})
			return nil
		}
		mode, _, _ := m.portsClient()
		p.busy = true
		src := p.src
		return func() tea.Msg {
			opened, err := src.Open(context.Background(), mode, r)
			return portOpenedMsg{opened, err}
		}
	}
	return nil
}

// request reads the form, or returns false for a number that is none.
func (p *portsPage) request() (r control.PortRequest, ok bool) {
	values := p.form.Values()
	text := func(id kit.FieldID) string { return strings.TrimSpace(values[id].Text) }
	if number := text(fieldPort); number != "" {
		n, err := strconv.ParseUint(number, 10, 16)
		if err != nil || n == 0 {
			return r, false
		}
		r.Port = int(n)
	}
	r.Destination = client.Destination{Service: text(fieldService), Person: text(fieldPerson), Machine: text(fieldMachine)}
	if i, err := strconv.Atoi(string(values[fieldRight].Choice)); err == nil && i < len(p.offered) {
		right := p.offered[i]
		r.Destination = client.Destination{Service: right.Service, Person: right.Person.Code, Machine: right.Machine.Code}
	}
	return r, true
}

func (m *model) askPortClose(o ports.Port) {
	ask, err := m.newDialog(winPortClose, kit.DialogSpec{
		Title: textPortClose, Question: m.text.Lookup(textPortCloseAsk, o.Address()), Consequence: m.text.Lookup(textPortCloseEffect),
		Answers: []kit.Answer{{Action: actEnter, Label: textPortClose}, {Action: actBack, Label: textCancel}},
		Default: actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.ports.ask, m.ports.marked = ask, o
}

func (m *model) answerPortClose(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok || answer != actEnter && answer != actBack {
		return nil
	}
	p := &m.ports
	p.ask = nil
	if answer == actBack || p.busy {
		return nil
	}
	p.busy = true
	mode, _, _ := m.portsClient()
	src, number := p.src, p.marked.Number
	return func() tea.Msg { return portClosedMsg{src.Close(context.Background(), mode, number)} }
}

// modal returns the open question of the page, if there is one.
func (p *portsPage) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case p.form != nil:
		return p.form, p.form.Input(), m.answerPort
	case p.ask != nil:
		return p.ask, p.ask.Input(), m.answerPortClose
	}
	return nil, kit.InputNavigation, nil
}

func (m *model) portsHints() []kit.Hint {
	if _, _, ok := m.portsClient(); m.page != pagePorts || !ok || !m.ports.known {
		return nil
	}
	reload := kit.Hint{Action: actReload, Label: kit.TextKeyReload}
	if !m.portsActive() {
		return []kit.Hint{reload}
	}
	hints := []kit.Hint{{Action: actNew, Label: textPortAdd}}
	if len(m.ports.items) > 0 {
		hints = append(hints, kit.Hint{Action: actDelete, Label: textPortClose})
	}
	return append(append(hints, m.checkHint()...), reload)
}

// portsText is what stands above the list, with what there is to know about the marked port.
func (m *model) portsText() string {
	text := m.text.Lookup(textClientPorts)
	p := &m.ports
	mode, _, ok := m.portsClient()
	switch {
	case !ok:
		return text + "\n\n" + m.noClientText()
	case p.known && p.err != nil:
		return text + "\n\n" + m.text.Lookup(textPortsFailed, p.err.Error())
	case p.src != nil && p.src.Unavailable(mode) != nil:
		return text + "\n\n" + m.text.Lookup(textPortsUnavailable)
	}
	o, ok := m.markedPort()
	if !ok {
		return text
	}
	if !o.Open {
		text += "\n\n" + m.text.Lookup(textPortProblem, o.Address(), o.Problem)
	}
	if l := o.Last; l != nil {
		text += "\n\n" + m.text.Lookup(textPortLast, o.Address(), l.At.Local().Format("2006-01-02 15:04:05")) + " " + m.refusalText(*l)
	}
	return text + m.checkText()
}

func (m *model) refusalText(l ports.Refusal) string {
	switch l.Reason {
	case ports.OtherUser:
		return m.text.Lookup(textPortOtherUser, l.UserName)
	case ports.UnknownUser:
		return m.text.Lookup(textPortUnknownUser)
	}
	return m.text.Lookup(textPortUnreachable, l.UserName, l.Message)
}
