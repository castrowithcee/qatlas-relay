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

	actPage     kit.ActionID = "page"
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
	actTheme    kit.ActionID = "set.theme"
	actLanguage kit.ActionID = "set.language"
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
	act := func(id kit.ActionID, level kit.KeyLevel, help kit.TextID, keys ...string) kit.Action {
		return kit.Action{ID: id, Level: level, DefaultKeys: keys, Help: help}
	}
	shared := []kit.ActionID{actQuit, actForceQuit, actHelp, actHelpF9, actBack, actSearch, actReload, actNew, actDelete, actSave, actCopy, actEdit}
	var table []kit.Action
	for _, a := range kit.StandardActions() {
		if slices.Contains(shared, a.ID) {
			table = append(table, a)
		}
	}
	return append(table,
		act(actPage, kit.LevelGlobal, textKeyPage, "1", "2", "3", "4", "5", "6", "7", "8", "9", "0"),
		act(actLeft, kit.LevelMove, kit.TextKeyLeft, "left"),
		act(actRight, kit.LevelMove, kit.TextKeyRight, "right"),
		act(actUp, kit.LevelMove, kit.TextKeyUp, "up"),
		act(actDown, kit.LevelMove, kit.TextKeyDown, "down"),
		act(actPageUp, kit.LevelMove, kit.TextKeyPageUp, "pgup"),
		act(actPageDown, kit.LevelMove, kit.TextKeyPageDown, "pgdown"),
		act(actFirst, kit.LevelMove, kit.TextKeyFirst, "home"),
		act(actLast, kit.LevelMove, kit.TextKeyLast, "end"),
		act(actEnter, kit.LevelMove, kit.TextKeyEnter, "enter"),
		act(actNext, kit.LevelMove, kit.TextKeyNext, "tab"),
		act(actPrev, kit.LevelMove, kit.TextKeyPrevious, "shift+tab"),
		act(actToggle, kit.LevelMove, kit.TextKeyToggle, "space"),
		act(actTheme, kit.LevelLetter, textKeyTheme, "t"),
		act(actLanguage, kit.LevelLetter, textKeyLanguage, "l"),
		act(actServer, kit.LevelLetter, textKeyServer, "s"),
		act(actProxy, kit.LevelLetter, textKeyProxy, "p"),
		act(actAuto, kit.LevelLetter, textKeyAuto, "u"),
		act(actCaddy, kit.LevelLetter, textKeyCaddy, "a"),
		act(actTraefik, kit.LevelLetter, textKeyTraefik, "x"),
		act(actDirect, kit.LevelLetter, textKeyDirect, "b"),
		act(actClient, kit.LevelLetter, textKeyClient, "g"),
		act(actSwitch, kit.LevelLetter, textKeySwitch, "z"),
		act(actJoin, kit.LevelLetter, textKeyJoin, "j"),
		act(actLeave, kit.LevelLetter, textKeyLeave, "h"),
		act(actCheck, kit.LevelLetter, textKeyCheck, "v"),
		act(actConfirm, kit.LevelLetter, textCheckConfirm, "y"),
		act(actMove, kit.LevelLetter, textMoveTitle, "M"),
		act(actOperator, kit.LevelLetter, textOperatorTitle, "o"),
		act(actCopyWindows, kit.LevelLetter, textInviteCopyPowerShell, "w"),
		act(actOutline, kit.LevelHelp, kit.TextHelpOutline, "o"),
	)
}
