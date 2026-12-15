package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the switch between a client of the signed-in user and a service of the system.
const (
	textKeySwitch        kit.TextID = "relay.key.switch"
	textKeyToSystem      kit.TextID = "relay.key.switch.system"
	textKeyToUser        kit.TextID = "relay.key.switch.user"
	textSwitch           kit.TextID = "relay.switch"
	textToSystemTitle    kit.TextID = "relay.switch.system.title"
	textToSystemAsk      kit.TextID = "relay.switch.system.ask"
	textToSystemEffect   kit.TextID = "relay.switch.system.effect"
	textToUserTitle      kit.TextID = "relay.switch.user.title"
	textToUserAsk        kit.TextID = "relay.switch.user.ask"
	textToUserEffect     kit.TextID = "relay.switch.user.effect"
	textSwitchedToSystem kit.TextID = "relay.switched.system"
	textSwitchedToUser   kit.TextID = "relay.switched.user"
	textSwitchedProgram  kit.TextID = "relay.switched.program"
	textSwitchedLeft     kit.TextID = "relay.switched.left"
)

func englishSwitch() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeySwitch:        "run the client without or with sign-in",
		textKeyToSystem:      "run without sign-in",
		textKeyToUser:        "run only for me",
		textSwitch:           "Switch",
		textToSystemTitle:    "Run without sign-in",
		textToSystemAsk:      "Make the client a service of the system, which starts with the machine?",
		textToSystemEffect:   "It then works while nobody is signed in. This needs administrator rights, so the system asks for a password or a permission. The machine stays the same one in its relay.",
		textToUserTitle:      "Run only for me",
		textToUserAsk:        "Remove the service of the system and run the client only while you are signed in?",
		textToUserEffect:     "This needs administrator rights, so the system asks for a password or a permission. The machine stays the same one in its relay.",
		textSwitchedToSystem: "The client is a service of the system now.",
		textSwitchedToUser:   "The client runs for you now and starts whenever you sign in.",
		textSwitchedProgram:  "Manage it with the program that it runs: %s",
		textSwitchedLeft:     "Its state in the old place could not be deleted and is not used any more: %s",
	}
}

func germanSwitch() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeySwitch:        "Client ohne oder mit Anmeldung betreiben",
		textKeyToSystem:      "Ohne Anmeldung betreiben",
		textKeyToUser:        "Nur für mich betreiben",
		textSwitch:           "Wechseln",
		textToSystemTitle:    "Ohne Anmeldung betreiben",
		textToSystemAsk:      "Den Client zum Systemdienst machen, der mit dem Rechner startet?",
		textToSystemEffect:   "Er arbeitet dann auch, während niemand angemeldet ist. Das braucht Adminrechte, deshalb fragt das System nach einem Passwort oder einer Erlaubnis. Der Rechner bleibt in seinem Relay derselbe.",
		textToUserTitle:      "Nur für mich betreiben",
		textToUserAsk:        "Den Systemdienst entfernen und den Client nur betreiben, während du angemeldet bist?",
		textToUserEffect:     "Das braucht Adminrechte, deshalb fragt das System nach einem Passwort oder einer Erlaubnis. Der Rechner bleibt in seinem Relay derselbe.",
		textSwitchedToSystem: "Der Client ist jetzt ein Systemdienst.",
		textSwitchedToUser:   "Der Client läuft jetzt für dich und startet bei jeder Anmeldung.",
		textSwitchedProgram:  "Verwalte ihn mit dem Programm, das er ausführt: %s",
		textSwitchedLeft:     "Sein Zustand am alten Ort ließ sich nicht löschen und wird nicht mehr benutzt: %s",
	}
}
