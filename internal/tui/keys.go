package tui

import (
	"slices"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// The actions of the key table. A click on a target runs the same action as its key.
const (
	actQuit      = kit.ActionQuit
	actForceQuit = kit.ActionForceQuit
	actHelp      = kit.ActionHelp
	actHelpF9    = kit.ActionHelpF9
	actBack      = kit.ActionBack
	actSearch    = kit.ActionSearch
	actReload    = kit.ActionReload
	actNew       = kit.ActionNew
	actDelete    = kit.ActionDelete
	actSave      = kit.ActionSave
	actCopy      = kit.ActionCopy
	actEdit      = kit.ActionEdit
	actUpdate    = kit.ActionUpdate
	actActions   = kit.ActionActions
	actActionsF4 = kit.ActionActionsF4
	actCommand   = kit.ActionCommand
	actMenu      = kit.ActionMenu
	actStart     = kit.ActionStart
	actStop      = kit.ActionStop
	actReject    = kit.ActionReject
	actFilter    = kit.ActionFilter
	actTest      = kit.ActionTest

	actLeft     kit.ActionID = "left"
	actRight    kit.ActionID = "right"
	actUp       kit.ActionID = "up"
	actDown     kit.ActionID = "down"
	actPageUp   kit.ActionID = "page.up"
	actPageDown kit.ActionID = "page.down"
	actFirst    kit.ActionID = "first"
	actLast     kit.ActionID = "last"
	actEnter    kit.ActionID = "enter"
	actNext     kit.ActionID = "tab.next"
	actPrev     kit.ActionID = "tab.prev"
	actToggle   kit.ActionID = "toggle"
	actOutline  kit.ActionID = "help.outline"
	actServer   kit.ActionID = "set.server"
	actAuto     kit.ActionID = "set.auto"
	actCaddy    kit.ActionID = "install.caddy"
	actTraefik  kit.ActionID = "install.traefik"
	actProxy    kit.ActionID = "use.proxy"
	actDirect   kit.ActionID = "use.port"
	actSwitch   kit.ActionID = "set.mode"
	actJoin     kit.ActionID = "relay.join"
	actLeave    kit.ActionID = "relay.leave"
	actBoot     kit.ActionID = "client.boot"
	actCheck    kit.ActionID = "machine.check"
	actConfirm  kit.ActionID = "machine.confirm"
	actOperator kit.ActionID = "member.operator"
	actMove     kit.ActionID = "server.move"
	actLimit    kit.ActionID = "member.limit"
	actLimitAll kit.ActionID = "member.limit.all"
	actHistory  kit.ActionID = "history.show"
	// The actions of the view of the past connections.
	actHistorySwitch kit.ActionID = "history.switch"
	actHistoryKeep   kit.ActionID = "history.keep"
	// actCopyWindows copies the command for PowerShell, actCopy the one for the other systems.
	actCopyWindows kit.ActionID = "copy.windows"
)

// dialogPage is the page of the key table for the answers of every question, whose keys act nowhere else.
const dialogPage = "dialog"

// actionPages are the pages an action acts on; one that is not listed acts on every page. Two actions may share a key
// where no page has both.
func actionPages() map[kit.ActionID][]string {
	lists := []string{string(pageShares), string(pageMembers), string(pageInvites), string(pageGroups), string(pageRights), string(pagePorts),
		string(pageRequests)}
	role := []string{string(startPage), string(pageStatus), string(pageOperation)}
	updates := []string{string(pageClientUpdates), string(pageServerUpdates)}
	return map[kit.ActionID][]string{
		actNew: lists, actDelete: append(slices.Clone(lists), dialogPage, string(pageConnections)), actReload: append(append(slices.Clone(lists), updates...), string(pageConnections)),
		actEdit: {string(pageRights)}, actCopy: {string(pageRights), dialogPage},

		actJoin: role, actServer: role, actMove: role,
		actTest:  {string(pageShares), string(pageRights), string(pagePorts)},
		actStart: {string(pageStatus)}, actStop: {string(pageStatus)}, actSwitch: {string(pageStatus)}, actLeave: {string(pageStatus)},
		actCheck: {string(pageStatus)}, actBoot: {string(pageStatus)}, actOperator: {string(pageMembers)}, actAuto: updates,
		actLimit: {string(pageMembers)}, actLimitAll: {string(pageMembers)},

		actHistory: {string(pageConnections)}, actHistorySwitch: {string(pageConnections)},
		actHistoryKeep: {string(pageConnections)}, actFilter: {string(pageConnections)},

		actConfirm: {dialogPage}, actReject: {dialogPage}, actProxy: {dialogPage}, actCaddy: {dialogPage}, actTraefik: {dialogPage},
		actDirect: {dialogPage}, actCopyWindows: {dialogPage},
	}
}

// pageKeys is the key table as the open page sees it, answerKeys as a question does.
func (m *model) pageKeys() *kit.Keymap   { return m.keys.Page(string(m.page)) }
func (m *model) answerKeys() *kit.Keymap { return m.keys.Page(dialogPage) }

// suggested are the actions whose keys the kit suggests. Its texts for them are about an entry of a list.
func suggested() []kit.Action {
	table := kit.SuggestedActions(map[kit.ActionID][]string{actStart: nil, actStop: nil, actReject: nil, actTest: nil})
	for i := range table {
		switch a := &table[i]; a.ID {
		case actStart:
			a.Help, a.Explain = textKeyClientStart, textExplainStart
		case actStop:
			a.Help, a.Explain = textKeyClientEnd, textExplainStop
		case actReject:
			a.Explain = textExplainReject
		case actTest:
			a.Help, a.Explain = textKeyService, textExplainService
		}
	}
	return table
}

// keyTable lists every action with its key. A key comes from the first of these that is free: the standard action of the
// kit, the key the kit suggests, a letter of the name.
func keyTable() []kit.Action {
	act := func(id kit.ActionID, level kit.KeyLevel, help, explain kit.TextID, keys ...string) kit.Action {
		return kit.Action{ID: id, Level: level, DefaultKeys: keys, Help: help, Explain: explain}
	}
	shared := []kit.ActionID{actQuit, actForceQuit, actHelp, actHelpF9, actBack, actSearch, actReload, actNew, actDelete, actSave, actCopy, actEdit, actUpdate, actFilter,
		actActions, actActionsF4, actCommand, actMenu}
	var table []kit.Action
	for _, a := range kit.StandardActions() {
		if slices.Contains(shared, a.ID) {
			if a.ID == actMenu { // the sentence of the kit is about the menu of an entry
				a.Explain = textExplainMenu
			}
			table = append(table, a)
		}
	}
	table = append(table, suggested()...)
	table = append(table,
		act(actLeft, kit.LevelMove, textKeyPrevPage, textExplainLeft, "left"),
		act(actRight, kit.LevelMove, textKeyNextPage, textExplainRight, "right"),
		act(actUp, kit.LevelMove, kit.TextKeyUp, textExplainUp, "up"),
		act(actDown, kit.LevelMove, kit.TextKeyDown, textExplainDown, "down"),
		act(actPageUp, kit.LevelMove, kit.TextKeyPageUp, textExplainPageUp, "pgup"),
		act(actPageDown, kit.LevelMove, kit.TextKeyPageDown, textExplainPageDown, "pgdown"),
		act(actFirst, kit.LevelMove, kit.TextKeyFirst, textExplainFirst, "home"),
		act(actLast, kit.LevelMove, kit.TextKeyLast, textExplainLast, "end"),
		act(actEnter, kit.LevelMove, kit.TextKeyEnter, textExplainEnter, "enter"),
		act(actNext, kit.LevelMove, kit.TextKeyNext, textExplainNext, "tab"),
		act(actPrev, kit.LevelMove, kit.TextKeyPrevious, textExplainPrevious, "shift+tab"),
		act(actToggle, kit.LevelMove, kit.TextKeyToggle, textExplainToggle, "space"),
		act(actServer, kit.LevelLetter, textKeyServer, textExplainServer, "u"),
		act(actProxy, kit.LevelLetter, textKeyProxy, textExplainProxy, "p"),
		act(actAuto, kit.LevelLetter, textKeyAuto, textExplainAuto, "a"),
		act(actCaddy, kit.LevelLetter, textKeyCaddy, textExplainCaddy, "a"),
		act(actTraefik, kit.LevelLetter, textKeyTraefik, textExplainTraefik, "t"),
		act(actDirect, kit.LevelLetter, textKeyDirect, textExplainDirect, "P"),
		act(actSwitch, kit.LevelLetter, textKeySwitch, textExplainSwitch, "w"),
		act(actJoin, kit.LevelLetter, textKeyJoin, textExplainJoin, "j"),
		act(actLeave, kit.LevelLetter, textKeyLeave, textExplainLeave, "L"),
		act(actCheck, kit.LevelLetter, textKeyCheck, textExplainCheck, "N"),
		act(actBoot, kit.LevelLetter, textKeyClientBoot, textExplainBoot, "a"),
		act(actConfirm, kit.LevelLetter, textCheckConfirm, textExplainConfirm, "y"),
		act(actMove, kit.LevelLetter, textMoveTitle, textExplainMove, "M"),
		act(actOperator, kit.LevelLetter, textOperatorTitle, textExplainOperator, "o"),
		act(actLimit, kit.LevelLetter, textLimitSet, textExplainLimit, "l"),
		act(actLimitAll, kit.LevelLetter, textLimitSetAll, textExplainLimitAll, "L"),
		act(actCopyWindows, kit.LevelLetter, textInviteCopyPowerShell, textExplainCopyWindows, "w"),
		act(actHistory, kit.LevelLetter, textHistoryShow, textExplainHistory, "h"),
		act(actHistorySwitch, kit.LevelLetter, textHistoryTurnOn, textExplainHistorySwitch, "w"),
		act(actHistoryKeep, kit.LevelLetter, textHistoryKeep, textExplainHistoryKeep, "K"),
		act(actOutline, kit.LevelHelp, kit.TextHelpOutline, textExplainOutline, "o"),
	)
	pages := actionPages()
	for i := range table {
		table[i].Pages = pages[table[i].ID]
	}
	return table
}
