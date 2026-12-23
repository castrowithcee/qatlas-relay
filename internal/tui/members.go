package tui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	pageMembers kit.TabID = "server-members"
	pageInvites kit.TabID = "server-invitations"
)

// inviter manages the members of the running server of a mode; tests answer it without a server.
type inviter interface {
	Members(ctx context.Context, mode state.Mode) ([]server.Member, error)
	Invitations(ctx context.Context, mode state.Mode) ([]server.Invitation, error)
	Invite(ctx context.Context, mode state.Mode, r server.Request) (server.Invited, error)
	Withdraw(ctx context.Context, mode state.Mode, id int64) error
	Remove(ctx context.Context, mode state.Mode, r server.Removal) error
	Rights(ctx context.Context, mode state.Mode) ([]server.Right, error)
	EndRight(ctx context.Context, mode state.Mode, id string) error
	grouper
	limiter
}

// serverMembers asks the server over its local channel.
type serverMembers struct{}

func (serverMembers) Members(ctx context.Context, mode state.Mode) ([]server.Member, error) {
	return control.Members(ctx, service.DialServer(mode))
}

func (serverMembers) Invitations(ctx context.Context, mode state.Mode) ([]server.Invitation, error) {
	return control.Invitations(ctx, service.DialServer(mode))
}

func (serverMembers) Invite(ctx context.Context, mode state.Mode, r server.Request) (server.Invited, error) {
	return control.Invite(ctx, service.DialServer(mode), r)
}

func (serverMembers) Withdraw(ctx context.Context, mode state.Mode, id int64) error {
	return control.Withdraw(ctx, service.DialServer(mode), id)
}

type (
	membersMsg struct {
		members     []server.Member
		invitations []server.Invitation
		rights      []server.Right
		groups      []server.Group
		everybody   server.Limits
		err         error
	}
	invitedMsg struct {
		invited server.Invited
		err     error
	}
	// withdrawnMsg answers a question of the pages that was carried out, such as an invitation taken back.
	withdrawnMsg struct{ err error }
)

// membersPage is the state behind the pages of the members, the invitations, the rights between members and the groups.
type membersPage struct {
	src         inviter
	read        bool // the lists were asked for since the page opened or something changed
	known       bool // the lists or err hold an answer
	members     []server.Member
	invitations []server.Invitation
	rights      []server.Right
	err         error
	people      *kit.List
	open        *kit.List
	given       *kit.List
	showRights  bool // the page of the members shows the rights

	form *formWindow
	busy bool // an invitation is being made

	made    *dialogWindow // shows the commands of invited
	invited server.Invited

	ask       *dialogWindow
	confirmed map[kit.ActionID]func(src inviter, mode state.Mode) error // what each answer to ask does

	group  groupsPage
	limits limitsPage
}

// modal returns the part of the pages that is open over them.
func (p *membersPage) modal(m *model) (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case p.form != nil:
		return p.form, p.form.Input(), m.answerInvite
	case p.group.form != nil:
		return p.group.form, p.group.form.Input(), m.answerGroup
	case p.limits.form != nil:
		return p.limits.form, p.limits.form.Input(), m.answerLimit
	case p.made != nil:
		return p.made, p.made.Input(), m.answerCommands
	case p.ask != nil:
		return p.ask, p.ask.Input(), m.answerQuestion
	}
	return nil, kit.InputNavigation, nil
}

func showsMembers(id kit.TabID) bool {
	return id == pageMembers || id == pageInvites || id == pageGroups
}

// managedServer is the server the person manages here: the first that answers them.
func (m *model) managedServer() (state.Mode, bool) { return m.managed(state.RoleServer) }

// loadMembers asks for the lists when one of the pages opens, with every look at the roles and after every change.
func (m *model) loadMembers() tea.Cmd {
	p := &m.members
	mode, ok := m.managedServer()
	if !showsMembers(m.page) || p.read || p.src == nil || !ok {
		return nil
	}
	p.read = true
	src := p.src
	return func() tea.Msg {
		members, err := src.Members(context.Background(), mode)
		var invitations []server.Invitation
		if err == nil {
			invitations, err = src.Invitations(context.Background(), mode)
		}
		var rights []server.Right
		if err == nil {
			rights, err = src.Rights(context.Background(), mode)
		}
		var groups []server.Group
		if err == nil {
			groups, err = src.Groups(context.Background(), mode)
		}
		var everybody server.Limits
		if err == nil {
			everybody, err = src.DefaultLimits(context.Background(), mode)
		}
		return membersMsg{members, invitations, rights, groups, everybody, err}
	}
}

// rebuildMembers builds the lists again for the language in force and keeps the marked entries.
func (m *model) rebuildMembers() error {
	p := &m.members
	var open []kit.ListItem
	for _, i := range p.invitations {
		var wanted []string
		for _, q := range i.Requests {
			wanted = append(wanted, q.Service)
		}
		kind := textInviteNew
		if i.Another {
			kind = textInviteAnother
		}
		open = append(open, kit.ListItem{ID: kit.ItemID(strconv.FormatInt(i.ID, 10)),
			Cells: []string{i.Person, m.text.Lookup(kind), i.Expires.Local().Format("2006-01-02 15:04"),
				foreign(strings.Join(wanted, ", "), 40)}})
	}
	err := m.rebuildPeople()
	if err != nil {
		return err
	}
	if p.open, err = m.newList(p.open, textInvitesNone, open, textMemberPerson, textInviteKind, textInviteExpires, textInviteWants); err != nil {
		return err
	}
	return errors.Join(m.rebuildMemberRights(), m.rebuildGroups())
}

// membersList is the list of the open page.
func (m *model) membersList() *kit.List {
	switch {
	case m.page == pageInvites:
		return m.members.open
	case m.page == pageGroups:
		return m.members.group.list
	case m.showsMemberRights():
		return m.members.given
	}
	return m.members.people
}

// newList makes a list with the columns and the marked entry of old; its last column takes the rest of the width.
func (m *model) newList(old *kit.List, empty kit.TextID, items []kit.ListItem, columns ...kit.TextID) (*kit.List, error) {
	spec := kit.ListSpec{
		Keys: kit.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack},
		Search: kit.SearchNone, Empty: empty}
	for i, title := range columns {
		spec.Columns = append(spec.Columns, kit.Column{Title: title, Flex: i == len(columns)-1})
	}
	list, err := kit.NewList(spec, m.keys, m.text)
	if err != nil {
		return nil, err
	}
	if err := list.SetItems(items); err != nil {
		return nil, err
	}
	if old != nil {
		if id, ok := old.Selected(); ok {
			list.Select(id)
		}
	}
	list.SetFocused(true)
	return list, nil
}

// membersActive reports whether one of the pages shows its list and takes its keys.
func (m *model) membersActive() bool {
	_, ok := m.managedServer()
	return showsMembers(m.page) && ok && m.members.known && m.members.err == nil
}

func (m *model) handleMembers(msg tea.Msg) {
	p := &m.members
	switch msg := msg.(type) {
	case membersMsg:
		p.known, p.members, p.invitations, p.rights, p.group.groups, p.err = true, msg.members, msg.invitations, msg.rights, msg.groups, msg.err
		p.limits.everybody = msg.everybody
		if err := m.rebuildMembers(); err != nil {
			m.fail(err)
		}
	case invitedMsg:
		p.busy, p.read = false, false
		switch {
		case msg.err == nil:
			p.form, p.invited = nil, msg.invited
			m.showCommands("")
		case p.form != nil:
			p.form.SetProblems([]kit.FormProblem{problemOf(msg.err)})
		default:
			m.fail(msg.err)
		}
	case limitSavedMsg:
		m.limitSaved(msg.err)
	case groupSavedMsg:
		m.groupSaved(msg.err)
	case withdrawnMsg:
		p.read = false
		if msg.err != nil {
			m.fail(msg.err)
		}
	}
}

// membersAction runs an action of the pages.
func (m *model) membersAction(action kit.ActionID) {
	p := &m.members
	if action == actReload {
		p.read = false
		return
	}
	if !m.membersActive() {
		return
	}
	if m.page == pageGroups {
		m.groupsAction(action)
		return
	}
	if action == actEnter && m.page == pageMembers {
		p.showRights = true
		return
	}
	if action == actNew && !m.showsMemberRights() {
		m.openInviteForm()
		return
	}
	if action != actDelete {
		return
	}
	if m.page == pageMembers {
		if m.members.showRights {
			m.askEndRight()
		} else {
			m.askMemberRemoval()
		}
		return
	}
	id, _ := p.open.Selected()
	if i := slices.IndexFunc(p.invitations, func(i server.Invitation) bool { return strconv.FormatInt(i.ID, 10) == string(id) }); i >= 0 {
		m.askWithdrawal(p.invitations[i])
	}
}

const (
	fieldPerson kit.FieldID = "person"
	fieldKind   kit.FieldID = "kind"

	kindNew     kit.ChoiceID = "new"
	kindAnother kit.ChoiceID = "another"
)

func formKeys() kit.FormKeys {
	return kit.FormKeys{Up: actUp, Down: actDown, Next: actNext, Prev: actPrev, PageUp: actPageUp, PageDown: actPageDown,
		Left: actLeft, Right: actRight, First: actFirst, Last: actLast, Enter: actEnter, Toggle: actToggle, Save: actSave, Back: actBack}
}

// openInviteForm asks whom to invite.
func (m *model) openInviteForm() {
	form, err := m.newForm(winInvite, kit.FormSpec{
		Title: textInviteTitle, Creates: true,
		Fields: append([]kit.FormField{
			{ID: fieldPerson, Kind: kit.FieldText, Label: textMemberPerson, Hint: textInvitePersonHint},
			{ID: fieldKind, Kind: kit.FieldChoice, Label: textInviteKind, Hint: textInviteKindHint, Value: kit.FormValue{Choice: kindNew},
				Choices: []kit.Choice{{ID: kindNew, Label: textInviteNew}, {ID: kindAnother, Label: textInviteAnother}}},
		}, m.wantFields()...),
		Keys:    formKeys(),
		Buttons: []kit.FormButton{{Action: actSave, Label: textInvite, Primary: true}, {Action: actBack, Label: textCancel}},
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.members.form = form
}

func (m *model) answerInvite(action kit.ActionID, _ bool) tea.Cmd {
	p := &m.members
	switch {
	case p.busy:
	case action == actBack:
		p.form = nil
	case action == actSave:
		values := p.form.Values()
		r := server.Request{Person: strings.TrimSpace(values[fieldPerson].Text), Another: values[fieldKind].Choice == kindAnother}
		if cause := m.inviteProblem(r); cause != "" {
			p.form.SetProblems([]kit.FormProblem{{Field: fieldPerson, Cause: m.text.Lookup(cause)}})
			return nil
		}
		var problem *kit.FormProblem
		if r.Requests, problem = m.wanted(values, r.Another); problem != nil {
			p.form.SetProblems([]kit.FormProblem{*problem})
			return nil
		}
		mode, _ := m.managedServer()
		p.busy = true
		src := p.src
		return func() tea.Msg {
			invited, err := src.Invite(context.Background(), mode, r)
			return invitedMsg{invited, err}
		}
	}
	return nil
}

// inviteProblem is why the server would refuse r, or empty. The server checks again; checking here names the field and
// speaks the language of the person.
func (m *model) inviteProblem(r server.Request) kit.TextID {
	p := &m.members
	known := slices.ContainsFunc(p.members, func(o server.Member) bool { return o.Person == r.Person })
	invited := slices.ContainsFunc(p.invitations, func(o server.Invitation) bool { return o.Person == r.Person && !o.Another })
	switch {
	case !protocol.ValidName(r.Person):
		return textInviteBadName
	case r.Another && !known:
		return textInviteUnknown
	case !r.Another && known:
		return textInviteTaken
	case !r.Another && invited:
		return textInviteOpen
	}
	return ""
}

// showCommands shows the commands of the new invitation, with a note below them.
func (m *model) showCommands(note string) {
	i := m.members.invited
	details := []kit.DialogLine{{Text: m.text.Lookup(textInviteShell)}, {Prefix: "  ", Text: i.Shell, Style: kit.StyleHint},
		{Text: m.text.Lookup(textInvitePowerShell)}, {Prefix: "  ", Text: i.PowerShell, Style: kit.StyleHint}}
	if note != "" {
		details = append([]kit.DialogLine{{Text: note, Style: kit.StyleWarn}}, details...)
	}
	made, err := m.newDialog(winInviteCommands, kit.DialogSpec{
		Title: textInviteTitle, Notice: true,
		Question:    m.text.Lookup(textInviteMade, i.Person),
		Consequence: m.text.Lookup(textInviteMadeOnce, i.Expires.Local().Format("2006-01-02 15:04")),
		Details:     details,
		Answers: []kit.Answer{{Action: actCopy, Label: textInviteCopyShell}, {Action: actCopyWindows, Label: textInviteCopyPowerShell},
			{Action: actBack, Label: textClose}},
		Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.members.made = made
}

// answerCommands copies a command and keeps the dialog open, or closes it.
func (m *model) answerCommands(answer kit.ActionID, ok bool) tea.Cmd {
	if !ok {
		return nil
	}
	command := m.members.invited.Shell
	switch answer {
	case actBack:
		m.members.made, m.members.invited = nil, server.Invited{}
		return nil
	case actCopyWindows:
		command = m.members.invited.PowerShell
	case actCopy:
	default:
		return nil
	}
	m.showCommands(m.text.Lookup(kit.TextCopyHandedOver) + ". " + m.text.Lookup(textInviteCopyElse))
	return tea.SetClipboard(command)
}

func (m *model) askWithdrawal(i server.Invitation) {
	ask, err := m.newDialog(winInviteWithdraw, kit.DialogSpec{
		Title: textInviteWithdrawTitle, Question: m.text.Lookup(textInviteWithdrawAsk, i.Person),
		Consequence: m.text.Lookup(textInviteWithdrawEffect),
		Answers:     []kit.Answer{{Action: actEnter, Label: textInviteWithdraw}, {Action: actBack, Label: textCancel}},
		Default:     actEnter, CloseOutside: actBack, Keys: dialogKeys(),
	})
	if err != nil {
		m.fail(err)
		return
	}
	m.members.ask = ask
	m.members.confirmed = map[kit.ActionID]func(inviter, state.Mode) error{
		actEnter: func(src inviter, mode state.Mode) error { return src.Withdraw(context.Background(), mode, i.ID) }}
}

// membersHints are the keys of the pages for the footer.
func (m *model) membersHints() []kit.Hint {
	if _, ok := m.managedServer(); !showsMembers(m.page) || !ok || !m.members.known {
		return nil
	}
	reload := kit.Hint{Action: actReload, Label: kit.TextKeyReload}
	if !m.membersActive() {
		return []kit.Hint{reload}
	}
	if m.showsMemberRights() {
		hints := []kit.Hint{{Action: actBack, Label: textPageServerMembers}, reload}
		if len(m.members.rights) > 0 {
			hints = append([]kit.Hint{{Action: actDelete, Label: textRightRevoke}}, hints...)
		}
		return hints
	}
	if m.page == pageGroups {
		hints := []kit.Hint{{Action: actNew, Label: textGroupAdd}}
		if len(m.members.group.groups) > 0 {
			hints = append(hints, kit.Hint{Action: actEnter, Label: textGroupEdit}, kit.Hint{Action: actDelete, Label: textGroupRemove})
		}
		return append(hints, reload)
	}
	hints := []kit.Hint{{Action: actNew, Label: textInvite}}
	if m.page == pageMembers && len(m.members.members) > 0 {
		hints = append(hints, kit.Hint{Action: actEnter, Label: textPageClientRights}, kit.Hint{Action: actDelete, Label: textRemove}, kit.Hint{Action: actOperator, Label: textOperatorSet},
			kit.Hint{Action: actLimit, Label: textLimitSet}, kit.Hint{Action: actLimitAll, Label: textLimitSetAll})
	}
	if m.page == pageInvites && len(m.members.invitations) > 0 {
		hints = append(hints, kit.Hint{Action: actDelete, Label: textInviteWithdraw})
	}
	return append(hints, reload)
}

// membersText is the sentence above the list, or instead of it.
func (m *model) membersText() string {
	text := m.text.Lookup(m.shown[m.index()].text)
	if m.showsMemberRights() {
		text = m.text.Lookup(textMemberRights)
	}
	if m.page == pageInvites && m.membersActive() {
		text += m.markedWants()
	}
	if _, ok := m.managedServer(); ok {
		if m.members.known && m.members.err != nil {
			text += "\n\n" + m.text.Lookup(textMembersFailed, m.members.err.Error())
		}
		return text
	}
	return text + "\n\n" + m.noServerText(textMembersNoServer)
}

// noServerText says why the person manages no server here: they may not, or else what stopped says.
func (m *model) noServerText(stopped kit.TextID) string {
	for _, i := range m.infos {
		if i.Role == state.RoleServer && i.Access == service.Denied {
			return m.deniedText(i.Role)
		}
	}
	return m.text.Lookup(stopped)
}
