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
	actClient   kit.ActionID = "set.client"
	actSwitch   kit.ActionID = "set.mode"
	actJoin     kit.ActionID = "relay.join"
	actLeave    kit.ActionID = "relay.leave"
	actCheck    kit.ActionID = "machine.check"
	actConfirm  kit.ActionID = "machine.confirm"
	actOperator kit.ActionID = "member.operator"
	actMove     kit.ActionID = "server.move"
	// actCopyWindows copies the command for PowerShell, actCopy the one for the other systems.
	actCopyWindows kit.ActionID = "copy.windows"
)

func keyTable() []kit.Action {
	act := func(id kit.ActionID, level kit.KeyLevel, help, explain kit.TextID, keys ...string) kit.Action {
		return kit.Action{ID: id, Level: level, DefaultKeys: keys, Help: help, Explain: explain}
	}
	shared := []kit.ActionID{actQuit, actForceQuit, actHelp, actHelpF9, actBack, actSearch, actReload, actNew, actDelete, actSave, actCopy, actEdit, actUpdate,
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
	return append(table,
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
		act(actServer, kit.LevelLetter, textKeyServer, textExplainServer, "s"),
		act(actProxy, kit.LevelLetter, textKeyProxy, textExplainProxy, "p"),
		act(actAuto, kit.LevelLetter, textKeyAuto, textExplainAuto, "u"),
		act(actCaddy, kit.LevelLetter, textKeyCaddy, textExplainCaddy, "a"),
		act(actTraefik, kit.LevelLetter, textKeyTraefik, textExplainTraefik, "x"),
		act(actDirect, kit.LevelLetter, textKeyDirect, textExplainDirect, "b"),
		act(actClient, kit.LevelLetter, textKeyClient, textExplainClient, "g"),
		act(actSwitch, kit.LevelLetter, textKeySwitch, textExplainSwitch, "z"),
		act(actJoin, kit.LevelLetter, textKeyJoin, textExplainJoin, "j"),
		act(actLeave, kit.LevelLetter, textKeyLeave, textExplainLeave, "h"),
		act(actCheck, kit.LevelLetter, textKeyCheck, textExplainCheck, "v"),
		act(actConfirm, kit.LevelLetter, textCheckConfirm, textExplainConfirm, "y"),
		act(actMove, kit.LevelLetter, textMoveTitle, textExplainMove, "M"),
		act(actOperator, kit.LevelLetter, textOperatorTitle, textExplainOperator, "o"),
		act(actCopyWindows, kit.LevelLetter, textInviteCopyPowerShell, textExplainCopyWindows, "w"),
		act(actOutline, kit.LevelHelp, kit.TextHelpOutline, textExplainOutline, "o"),
	)
}
