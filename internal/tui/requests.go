package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const pageRequests kit.TabID = "client-requests"

// requestsData is what the page of the requests shows and offers.
type requestsData struct {
	requests []client.AccessRequest
	people   []client.Person
	services []shares.Share
}

// requester handles the access requests of the running client of a mode; tests answer it without a client.
type requester interface {
	Requests(ctx context.Context, mode state.Mode) (requestsData, error)
	Ask(ctx context.Context, mode state.Mode, r client.AskRequest) error
	Confirm(ctx context.Context, mode state.Mode, r client.ConfirmRequest) error
	ConfirmSharing(ctx context.Context, mode state.Mode, r client.ConfirmRequest, s shares.Share) error
	Decline(ctx context.Context, mode state.Mode, id string) error
	Withdraw(ctx context.Context, mode state.Mode, id string) error
}

// clientRequests asks the client over its local channel.
type clientRequests struct{}

func (clientRequests) Requests(ctx context.Context, mode state.Mode) (data requestsData, err error) {
	dial := service.DialClient(mode)
	if data.requests, err = control.AccessRequests(ctx, dial); err != nil {
		return data, err
	}
	rights, err := control.Rights(ctx, dial)
	if err != nil {
		return data, err
	}
	data.people = rights.People
	data.services, err = control.Shares(ctx, dial)
	return data, err
}

func (clientRequests) Ask(ctx context.Context, mode state.Mode, r client.AskRequest) error {
	_, err := control.Ask(ctx, service.DialClient(mode), r)
	return err
}

func (clientRequests) Confirm(ctx context.Context, mode state.Mode, r client.ConfirmRequest) error {
	_, err := control.ConfirmAccess(ctx, service.DialClient(mode), r)
	return err
}

func (clientRequests) ConfirmSharing(ctx context.Context, mode state.Mode, r client.ConfirmRequest, s shares.Share) error {
	_, err := control.ConfirmAccessSharing(ctx, service.DialClient(mode), r, s)
	return err
}

func (clientRequests) Decline(ctx context.Context, mode state.Mode, id string) error {
	return control.DeclineAccess(ctx, service.DialClient(mode), id)
}

func (clientRequests) Withdraw(ctx context.Context, mode state.Mode, id string) error {
	return control.WithdrawAccess(ctx, service.DialClient(mode), id)
}

type (
	requestsMsg struct {
		data requestsData
		err  error
	}
	askedMsg    struct{ err error }
	answeredMsg struct{ err error }
	// endedMsg answers a request that was declined or withdrawn.
	endedMsg struct{ err error }
)

// requestsPage is the state behind the page of the requests.
type requestsPage struct {
	src   requester
	read  bool // the list was asked for since the page opened or something changed
	known bool // data or err hold an answer
	data  requestsData
	err   error
	list  *kit.List
	busy  bool // a request or an answer is on its way

	ask  *formWindow
	show *dialogWindow // the details of marked
	end  *dialogWindow // asks whether to decline or withdraw marked

	answer   *formWindow   // chooses what to give to marked
	grant    *dialogWindow // shows what marked would open and asks to do so
	powerful *dialogWindow // asks before a socket that gives practically root is shared
	share    shares.Share  // what is given; a target says that it is shared now

	// marked is the request as the open window shows it, which a reload of the list does not change.
	marked client.AccessRequest
}

// modal returns the part of the page that is open over it.
func (p *requestsPage) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case p.powerful != nil:
		return p.powerful, p.powerful.Input(), m.answerPowerful
	case p.grant != nil:
		return p.grant, p.grant.Input(), m.answerGrant
	case p.answer != nil:
		return p.answer, p.answer.Input(), m.answerChoice
	case p.ask != nil:
		return p.ask, p.ask.Input(), m.answerAsk
	case p.end != nil:
		return p.end, p.end.Input(), m.answerEnd
	case p.show != nil:
		return p.show, p.show.Input(), m.answerShow
	}
	return nil, kit.InputNavigation, nil
}

// unconfirmed reports whether the machine still waits for another one of the person to confirm it.
func (m *model) unconfirmed() bool {
	mode, ok := m.managedClient()
	return ok && slices.ContainsFunc(m.infos, func(i service.RoleInfo) bool {
		return i.Role == state.RoleClient && i.Mode == mode && i.Connection != nil && i.Connection.Unconfirmed
	})
}

func (m *model) loadRequests() tea.Cmd {
	p := &m.requests
	mode, ok := m.managedClient()
	if m.page != pageRequests || p.read || p.src == nil || !ok {
		return nil
	}
	p.read = true
	src := p.src
	return func() tea.Msg {
		data, err := src.Requests(context.Background(), mode)
		return requestsMsg{data, err}
	}
}

// foreign is text that somebody else wrote, on one line and no longer than width.
func foreign(text string, width int) string {
	return ansi.Truncate(strings.Join(strings.Fields(text), " "), width, "…")
}

func partyName(p client.Party) string { return foreign(nameOf(p), 24) }

var requestStates = map[string]kit.TextID{"open": textRequestOpen, "fulfilled": textRequestFulfilled,
	"declined": textRequestDeclined, "withdrawn": textRequestWithdrawn, "expired": textRequestExpired}

// stateText is the state of r in words, with the warning about a new person under a known name before all else.
func (m *model) stateText(r client.AccessRequest) string {
	if r.State == "open" && (r.Asker.Suspicious || r.Asked.Suspicious || r.For.Suspicious) {
		return m.text.Lookup(textRightSuspicious)
	}
	if id, ok := requestStates[r.State]; ok {
		return m.text.Lookup(id)
	}
	return r.State
}

// rebuildRequests builds the list again for the language in force and keeps the marked request.
func (m *model) rebuildRequests() error {
	var items []kit.ListItem
	for _, r := range m.requests.data.requests {
		direction, other := textRequestMade, r.Asked
		if r.Incoming {
			direction, other = textRequestReceived, r.Asker
		}
		expires := ""
		if r.State == "open" {
			expires = r.Expires.Local().Format("01-02")
		}
		items = append(items, kit.ListItem{ID: kit.ItemID(r.ID), Cells: []string{m.text.Lookup(direction), partyName(other),
			partyName(r.For), m.stateText(r), expires, foreign(r.Service, 40)}})
	}
	list, err := m.newList(m.requests.list, textRequestsNone, items, textRequestDirection, textMemberPerson, textRequestFor,
		textRequestState, textRequestExpires, textRightService)
	if err == nil {
		m.requests.list = list
	}
	return err
}

// requestsActive reports whether the page shows the list and takes its keys.
func (m *model) requestsActive() bool {
	_, ok := m.managedClient()
	return m.page == pageRequests && ok && !m.unconfirmed() && m.requests.known && m.requests.err == nil
}

func (m *model) handleRequests(msg tea.Msg) {
	p := &m.requests
	switch msg := msg.(type) {
	case requestsMsg:
		p.known, p.data, p.err = true, msg.data, msg.err
		if err := m.rebuildRequests(); err != nil {
			m.fail(err)
		}
	case askedMsg:
		p.busy, p.read = false, false
		switch {
		case msg.err == nil:
			p.ask = nil
			m.message = &kit.Message{Kind: kit.MessageResult, Text: m.text.Lookup(textRequestAsked)}
		case p.ask != nil:
			p.ask.SetProblems([]kit.FormProblem{m.requestProblem(msg.err)})
		default:
			m.fail(msg.err)
		}
	case answeredMsg:
		m.answered(msg.err)
	case endedMsg:
		p.busy, p.read = false, false
		if msg.err != nil {
			m.message = &kit.Message{Kind: kit.MessageError, Text: m.requestProblem(msg.err).Cause}
		}
	}
}

// requestErrors are the refusals about requests that the page words itself. The local channel keeps their messages only.
var requestErrors = map[string]kit.TextID{client.ErrServerNeedsUpdate.Message: textRequestsUpdate,
	client.ErrOpenAlready.Message: textRequestOpenAlready, client.ErrTooManyRequests.Message: textRequestTooMany}

func (m *model) requestProblem(err error) kit.FormProblem {
	if e, ok := errors.AsType[*core.Error](err); ok {
		if id, ok := requestErrors[e.Message]; ok {
			return kit.FormProblem{Cause: m.text.Lookup(id)}
		}
	}
	return problemOf(err)
}

func (m *model) markedRequest() (client.AccessRequest, bool) {
	id, _ := m.requests.list.Selected()
	i := slices.IndexFunc(m.requests.data.requests, func(r client.AccessRequest) bool { return r.ID == string(id) })
	if i < 0 {
		return client.AccessRequest{}, false
	}
	return m.requests.data.requests[i], true
}

// requestsAction runs an action of the page; the marked request is the one it is for.
func (m *model) requestsAction(action kit.ActionID) {
	if action == actReload {
		m.requests.read = false
		return
	}
	if !m.requestsActive() || m.requests.busy {
		return
	}
	marked, ok := m.markedRequest()
	switch {
	case action == actNew:
		m.openAskForm()
	case !ok:
	case action == actEnter && marked.Incoming && marked.State == "open":
		m.openAnswerForm(marked)
	case action == actEnter:
		m.showRequest(marked)
	case action == actDelete && marked.State == "open":
		m.askEnd(marked)
	}
}

func (m *model) askEnd(r client.AccessRequest) {
	question, button := m.text.Lookup(textRequestWithdrawAsk, partyName(r.Asked), foreign(r.Service, 40)), textRequestWithdraw
	if r.Incoming {
		question, button = m.text.Lookup(textRequestDeclineAsk, partyName(r.Asker), foreign(r.Service, 40)), textRequestDecline
	}
	ask, err := m.newDialog(winRequestEnd, kit.DialogSpec{
		Title: textRequestTitle, Question: question, Consequence: m.text.Lookup(textRequestEndEffect),
		Answers: []kit.Answer{{Action: actEnter, Label: button}, {Action: actBack, Label: textCancel}},
		Default: actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.requests.end, m.requests.marked = ask, r
}

func (m *model) answerEnd(answer kit.ActionID, ok bool) tea.Cmd {
	p := &m.requests
	if !ok || answer != actEnter && answer != actBack {
		return nil
	}
	p.end = nil
	if answer == actBack {
		return nil
	}
	mode, _ := m.managedClient()
	end, id := p.src.Withdraw, p.marked.ID
	if p.marked.Incoming {
		end = p.src.Decline
	}
	p.busy = true
	return func() tea.Msg { return endedMsg{end(context.Background(), mode, id)} }
}

// showRequest shows everything about a request that waits for no answer of this person.
func (m *model) showRequest(r client.AccessRequest) {
	details := append(m.partyLines(textRequestAskedBy, r.Asker), m.partyLines(textRequestAskedOf, r.Asked)...)
	details = append(details, m.partyLines(textRequestRightFor, r.For)...)
	details = append(details, m.requestLines(r)...)
	if !r.Expires.IsZero() {
		details = append(details, kit.DialogLine{Text: m.text.Lookup(textRequestExpiresAt, r.Expires.Local().Format("2006-01-02 15:04"))})
	}
	dialog, err := m.newDialog(winRequestShow, kit.DialogSpec{
		Title: textRequestTitle, Notice: true, Question: m.stateText(r), Details: details,
		Answers: []kit.Answer{{Action: actBack, Label: textClose}}, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.requests.show = dialog
}

func (m *model) answerShow(answer kit.ActionID, ok bool) tea.Cmd {
	if ok && answer == actBack {
		m.requests.show = nil
	}
	return nil
}

// partyLines name a person with their security code, whether it was compared, and a warning about a known name.
func (m *model) partyLines(label kit.TextID, p client.Party) []kit.DialogLine {
	compared := textRightNotCompared
	if p.Compared {
		compared = textRightCompared
	}
	lines := []kit.DialogLine{{Text: m.text.Lookup(label, partyName(p), m.text.Lookup(compared))}, {Prefix: "  ", Text: p.Code, Style: kit.StyleHint}}
	if p.Suspicious {
		lines = append(lines, kit.DialogLine{Text: m.text.Lookup(textRightCareful), Style: kit.StyleWarn})
	}
	return lines
}

// requestLines are the texts that the asking person wrote.
func (m *model) requestLines(r client.AccessRequest) []kit.DialogLine {
	lines := []kit.DialogLine{{Text: m.text.Lookup(textRequestWanted, foreign(r.Service, 60))}}
	if r.Reason != "" {
		lines = append(lines, kit.DialogLine{Text: m.text.Lookup(textRequestReason, foreign(r.Reason, 120))})
	}
	return lines
}

func (m *model) requestsHints() []kit.Hint {
	if _, ok := m.managedClient(); m.page != pageRequests || !ok || !m.requests.known {
		return nil
	}
	reload := kit.Hint{Action: actReload, Label: kit.TextKeyReload}
	if !m.requestsActive() {
		return []kit.Hint{reload}
	}
	hints := []kit.Hint{{Action: actNew, Label: textRequestAsk}}
	switch r, ok := m.markedRequest(); {
	case !ok:
	case r.State != "open":
		hints = append(hints, kit.Hint{Action: actEnter, Label: textRequestShow})
	case r.Incoming:
		hints = append(hints, kit.Hint{Action: actEnter, Label: textRequestAnswer}, kit.Hint{Action: actDelete, Label: textRequestDecline})
	default:
		hints = append(hints, kit.Hint{Action: actEnter, Label: textRequestShow}, kit.Hint{Action: actDelete, Label: textRequestWithdraw})
	}
	return append(hints, reload)
}

// requestsPageText is the sentence above the list, or instead of it.
func (m *model) requestsPageText() string {
	text := m.text.Lookup(textClientRequests)
	p := &m.requests
	switch _, ok := m.managedClient(); {
	case !ok:
		return text + "\n\n" + m.noClientText()
	case m.unconfirmed():
		return text + "\n\n" + m.text.Lookup(textRequestsUnconfirmed)
	case !p.known || p.err == nil:
		return text
	}
	if e, ok := errors.AsType[*core.Error](p.err); ok && e.Message == client.ErrServerNeedsUpdate.Message {
		return text + "\n\n" + m.text.Lookup(textRequestsUpdate)
	}
	return text + "\n\n" + m.text.Lookup(textRequestsFailed, p.err.Error())
}
