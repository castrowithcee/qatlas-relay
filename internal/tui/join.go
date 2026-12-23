package tui

import (
	"context"
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/output"
	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pageStatus kit.TabID = "client-status"

// joiner makes this machine a client of a relay and decides about new machines; tests answer it without a client.
type joiner interface {
	Join(ctx context.Context, mode state.Mode, r control.JoinRequest) (service.Joined, error)
	Waiting(ctx context.Context, mode state.Mode, joined service.Joined) ([]client.AccessRequest, error)
	Decide(ctx context.Context, mode state.Mode, op control.Operation, code string) error
	Leave(ctx context.Context, mode state.Mode, person bool) (service.Left, error)
}

// thisClient joins on the machine the interface runs on.
type thisClient struct{}

func (thisClient) Join(ctx context.Context, mode state.Mode, r control.JoinRequest) (service.Joined, error) {
	return service.Join(ctx, mode, r)
}

func (thisClient) Waiting(ctx context.Context, mode state.Mode, joined service.Joined) ([]client.AccessRequest, error) {
	return service.WaitingRequests(ctx, mode, joined)
}

func (thisClient) Decide(ctx context.Context, mode state.Mode, op control.Operation, code string) error {
	return control.Decide(ctx, service.DialClient(mode), op, code)
}

type (
	joinedMsg struct {
		mode   state.Mode
		joined service.Joined
		err    error
	}
	// waitingMsg are the requests that wait after a join.
	waitingMsg struct{ requests []client.AccessRequest }
	decidedMsg struct {
		op  control.Operation
		err error
	}
)

// joining is the state of a join and of the question about a new machine.
type joining struct {
	src  joiner
	form *formWindow
	busy bool
	note string // what came of the last attempt

	ask     *dialogWindow
	machine client.Machine // the one the question is about
}

// joinMode is the client that would join: the one the person manages if it belongs to no relay, else the one of the
// signed-in user where no client is set up.
func (m *model) joinMode() (state.Mode, bool) {
	if mode, ok := m.managedClient(); ok {
		s := m.connectionOf(mode)
		return mode, s != nil && (s.Phase == client.Unset || s.Phase == client.Removed)
	}
	return state.ModeUser, !slices.Contains(rolesOf(m.infos), state.RoleClient)
}

func (m *model) connectionOf(mode state.Mode) *client.Status {
	for _, i := range m.infos {
		if i.Role == state.RoleClient && i.Mode == mode {
			return i.Connection
		}
	}
	return nil
}

// offersJoin reports whether the open page offers to join a relay. A machine that only serves one has no page of a
// client, so the page of its server offers it as well.
func (m *model) offersJoin() bool {
	_, ok := m.joinMode()
	return ok && m.join.src != nil && !m.join.busy && (m.page == startPage || m.page == pageStatus || m.page == pageOperation)
}

// newMachine is a machine that waits for the confirmation of the person, if the open page asks about it.
func (m *model) newMachine() (client.Machine, bool) {
	mode, ok := m.managedClient()
	if s := m.connectionOf(mode); ok && s != nil && m.page == pageStatus {
		if i := slices.IndexFunc(s.Machines, func(m client.Machine) bool { return m.Waiting }); i >= 0 {
			return s.Machines[i], true
		}
	}
	return client.Machine{}, false
}

func (m *model) joinHints() []kit.Hint {
	var hints []kit.Hint
	if _, ok := m.newMachine(); ok {
		hints = append(hints, kit.Hint{Action: actCheck, Label: textKeyCheck})
	}
	if m.offersJoin() {
		hints = append(hints, kit.Hint{Action: actJoin, Label: textKeyJoin})
	}
	return hints
}

const (
	fieldInvitation kit.FieldID = "invitation"
	fieldMachine    kit.FieldID = "machine"
)

func (m *model) openJoinForm() {
	if !m.offersJoin() {
		return
	}
	name, _ := client.MachineName("")
	form, err := m.newForm(winJoin, kit.FormSpec{
		Title: textJoinTitle, Lead: textJoinLead, Creates: true,
		Fields: []kit.FormField{
			// Whoever sees the invitation could use it first, so it is not shown.
			{ID: fieldInvitation, Kind: kit.FieldMasked, Label: textJoinInvitation, Hint: textJoinInvitationHint},
			{ID: fieldMachine, Kind: kit.FieldText, Label: textJoinName, Hint: textJoinNameHint, Value: kit.FormValue{Text: name}},
		},
		Keys:    formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textKeyJoin, Primary: true}, {Action: actBack, Label: textCancel}},
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.join.form, m.join.note = form, ""
}

func (m *model) answerJoin(action kit.ActionID, _ bool) tea.Cmd {
	j := &m.join
	switch {
	case j.busy:
	case action == actBack:
		j.form = nil
	case action == actSave:
		values := j.form.Values()
		r := control.JoinRequest{Invitation: values[fieldInvitation].Text, Name: values[fieldMachine].Text}
		// Checking here names the field and speaks the language of the person.
		if _, err := client.ParseInvitation(r.Invitation); err != nil {
			j.form.SetProblems([]kit.FormProblem{{Field: fieldInvitation, Cause: m.text.Lookup(textJoinDamaged)}})
			return nil
		}
		if _, err := client.MachineName(r.Name); err != nil {
			j.form.SetProblems([]kit.FormProblem{{Field: fieldMachine, Cause: m.text.Lookup(textJoinBadName)}})
			return nil
		}
		mode, _ := m.joinMode()
		j.busy = true
		src := j.src
		return func() tea.Msg {
			joined, err := src.Join(context.Background(), mode, r)
			return joinedMsg{mode, joined, err}
		}
	}
	return nil
}

func (m *model) handleJoin(msg tea.Msg) tea.Cmd {
	j := &m.join
	switch msg := msg.(type) {
	case joinedMsg:
		j.busy = false
		if msg.err != nil {
			problem := problemOf(msg.err)
			if e, ok := errors.AsType[*core.Error](msg.err); ok && e.Code == output.CodeNotFound {
				problem = kit.FormProblem{Cause: m.text.Lookup(textJoinRefused), NextStep: m.text.Lookup(textJoinRefusedNext)}
			}
			j.form.SetProblems([]kit.FormProblem{problem})
			return nil
		}
		j.form, j.note = nil, m.text.Lookup(textJoinDone, msg.joined.Address)
		// The page of the client tells the rest, and everything about one that runs.
		if msg.joined.Idle == nil {
			return tea.Batch(m.readStatus(), m.lookForRequests(msg.mode, msg.joined))
		}
		j.note += "\n\n" + explained(msg.joined.Idle)
		if msg.joined.Unconfirmed {
			j.note += "\n\n" + m.text.Lookup(textUnconfirmed, msg.joined.Code)
		}
	case waitingMsg:
		j.note += m.waitingNote(msg.requests)
	case decidedMsg:
		if msg.err != nil {
			m.fail(msg.err)
			return nil
		}
		id := textCheckConfirmed
		if msg.op == control.OpReject {
			id = textCheckRejected
		}
		m.tell(kit.MessageResult, m.text.Lookup(id))
	}
	return m.readStatus()
}

// lookForRequests asks for what waits after a join. A failure says nothing: the join worked, and the status shows them.
func (m *model) lookForRequests(mode state.Mode, joined service.Joined) tea.Cmd {
	src := m.join.src
	return func() tea.Msg {
		requests, _ := src.Waiting(context.Background(), mode, joined)
		return waitingMsg{requests}
	}
}

// waitingNote names the requests that wait and where they are answered.
func (m *model) waitingNote(requests []client.AccessRequest) string {
	if len(requests) == 0 {
		return ""
	}
	note := "\n\n" + m.text.Lookup(textJoinRequests, len(requests))
	for _, r := range requests {
		note += "\n  " + m.text.Lookup(textInviteWantLine, foreign(r.Service, 40), partyName(r.For), foreign(r.Reason, 60))
	}
	return note
}

// askMachine asks whether a new machine belongs to the person. No answer is the default, because only the comparison
// of the codes tells it from a foreign one.
func (m *model) askMachine() {
	machine, ok := m.newMachine()
	if !ok {
		return
	}
	ask, err := m.newDialog(winMachine, kit.DialogSpec{
		Title: textCheckTitle, Question: m.text.Lookup(textCheckAsk, machine.Name),
		Consequence: m.text.Lookup(textCheckEffect),
		Details:     []kit.DialogLine{{Prefix: "  ", Text: machine.Code}},
		Answers: []kit.Answer{{Action: actConfirm, Label: textCheckConfirm}, {Action: actReject, Label: textCheckReject},
			{Action: actBack, Label: textCheckLater}},
		Danger: actReject, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.join.ask, m.join.machine = ask, machine
}

func (m *model) answerMachine(answer kit.ActionID, ok bool) tea.Cmd {
	ops := map[kit.ActionID]control.Operation{actConfirm: control.OpConfirm, actReject: control.OpReject}
	if op := ops[answer]; !ok || op == "" && answer != actBack {
		return nil
	}
	m.join.ask = nil
	op := ops[answer]
	if op == "" {
		return nil
	}
	mode, _ := m.managedClient()
	src, code := m.join.src, m.join.machine.Code
	return func() tea.Msg { return decidedMsg{op, src.Decide(context.Background(), mode, op, code)} }
}

// personText tells on the status page whom this machine belongs to and which machine waits.
func (m *model) personText(s client.Status) string {
	if s.Person == "" {
		return ""
	}
	text := "\n" + m.text.Lookup(textPerson, s.Person)
	if s.Unconfirmed {
		return text + "\n\n" + m.text.Lookup(textUnconfirmed, s.Code)
	}
	text += "\n" + m.text.Lookup(textOwnCode, s.Code)
	if machine, ok := m.newMachine(); ok {
		text += "\n\n" + m.text.Lookup(textWaitingMachine, machine.Name, machine.Code)
	}
	return text
}

// withJoinNote adds what came of a join to the text of the page that offered it. On the start page it stands
// first, since the code to compare must not fall off a small screen.
func (m *model) withJoinNote(text string) string {
	if m.join.note == "" || m.page != startPage && m.page != pageStatus && m.page != pageOperation {
		return text
	}
	if m.page == startPage {
		return m.join.note + "\n\n" + text
	}
	return text + "\n\n" + m.join.note
}
