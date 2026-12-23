package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// windowID is one kind of window over a page. Every part that opens over a page carries one, so the help knows what is
// open. The names below are the screen IDs of the help pages.
type windowID int

const (
	winActions windowID = iota
	winCommands
	winMenu
	winSetupDomain
	winSetupWay
	winSetupPlan
	winMove
	winJoin
	winMachine
	winClientStop
	winClientBoot
	winClientLinger
	winMode
	winLeave
	winUpdate
	winShare
	winShareRemove
	winShareConfirm
	winRightGive
	winRightGroup
	winRightRevoke
	winRightCode
	winContact
	winRightUsers
	winRightUsersJoin
	winRequestAsk
	winRequestConfirm
	winRequestGrant
	winRequestPowerful
	winRequestEnd
	winRequestShow
	winPort
	winPortClose
	winInvite
	winInviteCommands
	winInviteWithdraw
	winMemberRemove
	winMemberRightEnd
	winOperator
	winLimit
	winLimitAll
	winGroup
	winGroupRemove
	winHistoryOn
	winHistoryShorten
	winHistoryDelete
	winHistoryKeep
	winHistoryFilter

	windowCount // the last one, so that a window without a help page fails the test
)

var windowNames = [windowCount]string{
	winActions: "overview/actions", winCommands: "overview/commands", winMenu: "overview/menu",
	winSetupDomain: "dialog/setup.domain", winSetupWay: "dialog/setup.way", winSetupPlan: "dialog/setup.plan", winMove: "form/server.move",
	winJoin: "form/relay.join", winMachine: "dialog/machine.check", winClientStop: "dialog/client.stop", winClientBoot: "dialog/client.boot",
	winClientLinger: "dialog/client.linger", winMode: "dialog/client.mode",
	winLeave: "dialog/relay.leave", winUpdate: "dialog/update.install",
	winShare: "form/share", winShareRemove: "dialog/share.remove", winShareConfirm: "dialog/share.confirm",
	winRightGive: "form/right.give", winRightGroup: "dialog/right.group", winRightRevoke: "dialog/right.revoke", winRightCode: "dialog/right.code",
	winContact: "dialog/contact", winRightUsers: "form/right.users", winRightUsersJoin: "dialog/right.users.join",
	winRequestAsk: "form/request.ask", winRequestConfirm: "form/request.confirm", winRequestGrant: "dialog/request.confirm",
	winRequestPowerful: "dialog/request.powerful", winRequestEnd: "dialog/request.end", winRequestShow: "dialog/request.show",
	winPort: "form/port", winPortClose: "dialog/port.close",
	winInvite: "form/invitation", winInviteCommands: "dialog/invitation.commands", winInviteWithdraw: "dialog/invitation.withdraw",
	winMemberRemove: "dialog/member.remove", winMemberRightEnd: "dialog/member.right.end", winOperator: "dialog/operator",
	winLimit: "form/member.limit", winLimitAll: "form/limit.all",
	winGroup: "form/group", winGroupRemove: "dialog/group.remove",
	winHistoryOn: "dialog/history.on", winHistoryShorten: "dialog/history.shorten", winHistoryDelete: "dialog/history.delete",
	winHistoryKeep: "form/history.keep", winHistoryFilter: "form/history.filter",
}

// String is the screen ID of the window, or empty for one without a name.
func (id windowID) String() string {
	if id < 0 || id >= windowCount {
		return ""
	}
	return windowNames[id]
}

func (id windowID) window() windowID { return id }

// window is a part that says which window it is.
type window interface {
	kit.Modal
	window() windowID
}

type dialogWindow struct {
	*kit.Dialog
	windowID
}

type formWindow struct {
	*kit.Form
	windowID
}

// Click also takes the keys that the form names in its last line or in the footer.
func (f *formWindow) Click(r kit.MouseResult) (kit.ActionID, bool) {
	if r.Handled && r.Action != "" && r.Item == "" && r.Zone != kit.ZoneOutside {
		return f.Act(r.Action)
	}
	return f.Form.Click(r)
}

// newDialog is the only way to a question over a page, newForm the one to a form, so none opens without its ID.
func (m *model) newDialog(id windowID, spec kit.DialogSpec) (*dialogWindow, error) {
	if id.String() == "" {
		return nil, fmt.Errorf("the window %d has no name", id)
	}
	d, err := kit.NewDialog(spec, m.answerKeys(), m.text)
	return &dialogWindow{d, id}, err
}

func (m *model) newForm(id windowID, spec kit.FormSpec) (*formWindow, error) {
	if id.String() == "" {
		return nil, fmt.Errorf("the window %d has no name", id)
	}
	f, err := kit.NewForm(spec, m.keys, m.text)
	return &formWindow{f, id}, err
}

// everywhere runs the actions that act over a window as over a page: the help and the action overview. Neither stands
// over the other for long: the overview key closes the help, as the last line of the help says.
func (m *model) everywhere(action kit.ActionID) bool {
	switch action {
	case actHelp, actHelpF9:
		if m.help != nil {
			return false // closes itself, or ends its search first
		}
		m.openHelp()
	case actActions, actActionsF4:
		if m.over.actions != nil && m.help == nil {
			return false
		}
		m.help = nil
		m.openActions()
	default:
		return false
	}
	return true
}

// windowActions lists what the open window w can do, for the action overview over it. Back is missing, since it closes
// the overview itself.
func windowActions(w kit.Modal) []kit.ActionOverviewRow {
	var rows []kit.ActionOverviewRow
	listed := map[kit.ActionID]bool{"": true, actBack: true}
	for _, h := range w.Hints() {
		if !listed[h.Action] {
			rows = append(rows, kit.ActionOverviewRow{Action: h.Action, Name: h.Label})
		}
		listed[h.Action] = true
	}
	return rows
}

// actIn runs an action in the window w as a click on its key there does, unless w is gone by now.
func (m *model) actIn(w kit.Modal, action kit.ActionID) tea.Cmd {
	open, _, answer := m.window()
	switch {
	case action == actHelp:
		m.openHelp()
	case open == w:
		return answer(w.Click(kit.MouseResult{Action: action, Handled: true}))
	}
	return nil
}
