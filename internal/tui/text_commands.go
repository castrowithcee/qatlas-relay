package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the command line: what a command does and why it does not act now.
const (
	textGoPage       kit.TextID = "relay.command.go.page"
	textGoNoClient   kit.TextID = "relay.command.go.noclient"
	textGoNoServer   kit.TextID = "relay.command.go.noserver"
	textGoNoStart    kit.TextID = "relay.command.go.nostart"
	textDoElsewhere  kit.TextID = "relay.command.do.elsewhere"
	textDoNoRole     kit.TextID = "relay.command.do.norole"
	textIdleJoin     kit.TextID = "relay.command.idle.join"
	textIdleLeave    kit.TextID = "relay.command.idle.leave"
	textIdleCheck    kit.TextID = "relay.command.idle.check"
	textIdleStart    kit.TextID = "relay.command.idle.start"
	textIdleStop     kit.TextID = "relay.command.idle.stop"
	textIdleBoot     kit.TextID = "relay.command.idle.boot"
	textIdleSwitch   kit.TextID = "relay.command.idle.switch"
	textIdleServer   kit.TextID = "relay.command.idle.server"
	textIdleOperator kit.TextID = "relay.command.idle.operator"
	textIdleLimit    kit.TextID = "relay.command.idle.limit"
	textIdleLimitAll kit.TextID = "relay.command.idle.limit.all"
	textIdleAuto     kit.TextID = "relay.command.idle.auto"
)

func englishCommands() map[kit.TextID]string {
	return map[kit.TextID]string{
		textGoPage:       "Opens %s",
		textGoNoClient:   "No client is set up on this machine. Join a relay first.",
		textGoNoServer:   "No server is set up on this machine. Set it up first.",
		textGoNoStart:    "The start page shows only until a role is set up.",
		textDoElsewhere:  "This acts on another page: %s",
		textDoNoRole:     "The role for this is not set up on this machine.",
		textIdleJoin:     "This machine has a relay already, or you may not manage its client.",
		textIdleLeave:    "This needs a connected client that you may manage.",
		textIdleCheck:    "No new machine of yours waits for you.",
		textIdleStart:    "Your client runs already, or the client is a service of the system.",
		textIdleBoot:     "Your client starts at boot already, the system cannot do that, or the client is a service of the system.",
		textIdleStop:     "Your client does not run, or the client is a service of the system.",
		textIdleSwitch:   "This needs a client that is set up to start by itself.",
		textIdleServer:   "A setup of the server is under way.",
		textIdleOperator: "This needs a marked member and a server that you may manage.",
		textIdleLimit:    "This needs a marked member and a server that you may manage.",
		textIdleLimitAll: "This needs a server that you may manage and a member of it.",
		textIdleAuto:     "An update is under way, or qrelay has to be started again first.",
	}
}

func germanCommands() map[kit.TextID]string {
	return map[kit.TextID]string{
		textGoPage:       "Öffnet %s",
		textGoNoClient:   "Auf diesem Rechner ist kein Client eingerichtet. Tritt zuerst einem Relay bei.",
		textGoNoServer:   "Auf diesem Rechner ist kein Server eingerichtet. Richte ihn zuerst ein.",
		textGoNoStart:    "Die Startseite gibt es nur, bis eine Rolle eingerichtet ist.",
		textDoElsewhere:  "Das wirkt auf einer anderen Seite: %s",
		textDoNoRole:     "Die Rolle dafür ist auf diesem Rechner nicht eingerichtet.",
		textIdleJoin:     "Dieser Rechner hat schon ein Relay, oder du darfst seinen Client nicht verwalten.",
		textIdleLeave:    "Das braucht einen verbundenen Client, den du verwalten darfst.",
		textIdleCheck:    "Kein neuer Rechner von dir wartet auf dich.",
		textIdleStart:    "Dein Client läuft schon, oder der Client ist ein Systemdienst.",
		textIdleBoot:     "Dein Client startet schon beim Hochfahren, das System kann das nicht, oder der Client ist ein Systemdienst.",
		textIdleStop:     "Dein Client läuft nicht, oder der Client ist ein Systemdienst.",
		textIdleSwitch:   "Das braucht einen Client, der von selbst startet.",
		textIdleServer:   "Eine Einrichtung des Servers läuft gerade.",
		textIdleOperator: "Das braucht ein markiertes Mitglied und einen Server, den du verwalten darfst.",
		textIdleLimit:    "Das braucht ein markiertes Mitglied und einen Server, den du verwalten darfst.",
		textIdleLimitAll: "Das braucht einen Server, den du verwalten darfst, und ein Mitglied darin.",
		textIdleAuto:     "Ein Update läuft gerade, oder qrelay muss zuerst neu gestartet werden.",
	}
}
