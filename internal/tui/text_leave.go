package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about leaving a relay and removing members.
const (
	textKeyLeave      kit.TextID = "relay.key.leave"
	textLeaveTitle    kit.TextID = "relay.leave.title"
	textLeaveAsk      kit.TextID = "relay.leave.ask"
	textLeaveEffect   kit.TextID = "relay.leave.effect"
	textLeaveThis     kit.TextID = "relay.leave.this"
	textLeaveAll      kit.TextID = "relay.leave.all"
	textLeft          kit.TextID = "relay.left"
	textLeftStays     kit.TextID = "relay.left.stays"
	textLeftProblem   kit.TextID = "relay.left.problem"
	textRemove        kit.TextID = "relay.member.remove"
	textRemoveTitle   kit.TextID = "relay.member.remove.title"
	textRemoveAsk     kit.TextID = "relay.member.remove.ask"
	textRemoveEffect  kit.TextID = "relay.member.remove.effect"
	textRemoveMachine kit.TextID = "relay.member.remove.machine"
	textRemovePerson  kit.TextID = "relay.member.remove.person"
)

func englishLeave() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyLeave:      "leave the relay",
		textLeaveTitle:    "Leave the relay",
		textLeaveAsk:      "Leave the relay for good?",
		textLeaveEffect:   "Open connections end, the rights given and received are gone, and the client is removed from this machine with its key and the list of its shared services. You come back only with a new invitation.",
		textLeaveThis:     "this machine",
		textLeaveAll:      "all my machines",
		textLeft:          "This machine left the relay, and its client is removed.",
		textLeftStays:     "This machine left the relay. Its client still runs, without a relay.",
		textLeftProblem:   "This machine left the relay, but its client could not be removed: %s",
		textRemove:        "remove",
		textRemoveTitle:   "Remove",
		textRemoveAsk:     "Remove the machine %s, or %s with all machines?",
		textRemoveEffect:  "Open connections end at once, the rights given and received are gone, and the key never comes in again. Without the last confirmed machine the person goes as well.",
		textRemoveMachine: "the machine",
		textRemovePerson:  "the person",
	}
}

func germanLeave() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyLeave:      "Relay verlassen",
		textLeaveTitle:    "Relay verlassen",
		textLeaveAsk:      "Das Relay endgültig verlassen?",
		textLeaveEffect:   "Offene Verbindungen enden, vergebene und erhaltene Rechte verfallen, und der Client wird mit seinem Schlüssel und der Liste seiner Freigaben von diesem Rechner entfernt. Zurück kommst du nur mit einer neuen Einladung.",
		textLeaveThis:     "Dieser Rechner",
		textLeaveAll:      "Alle meine Rechner",
		textLeft:          "Dieser Rechner hat das Relay verlassen, sein Client ist entfernt.",
		textLeftStays:     "Dieser Rechner hat das Relay verlassen. Sein Client läuft noch, ohne Relay.",
		textLeftProblem:   "Dieser Rechner hat das Relay verlassen, aber sein Client ließ sich nicht entfernen: %s",
		textRemove:        "Entfernen",
		textRemoveTitle:   "Entfernen",
		textRemoveAsk:     "Den Rechner %s entfernen oder %s mit allen Rechnern?",
		textRemoveEffect:  "Offene Verbindungen enden sofort, vergebene und erhaltene Rechte verfallen, und der Schlüssel kommt nie wieder hinein. Ohne den letzten bestätigten Rechner geht auch die Person.",
		textRemoveMachine: "Den Rechner",
		textRemovePerson:  "Die Person",
	}
}
