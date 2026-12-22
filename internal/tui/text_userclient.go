package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the client of the signed-in user.
const (
	textKeyClientStart     kit.TextID = "relay.key.client.start"
	textKeyClientEnd       kit.TextID = "relay.key.client.end"
	textClientStopped      kit.TextID = "relay.client.stopped"
	textClientForYou       kit.TextID = "relay.client.foryou"
	textClientAtSignIn     kit.TextID = "relay.client.signin"
	textClientByHand       kit.TextID = "relay.client.byhand"
	textClientStartUnknown kit.TextID = "relay.client.startunknown"
	textClientStarted      kit.TextID = "relay.client.started"
	textClientEnded        kit.TextID = "relay.client.ended"
	textClientEndTitle     kit.TextID = "relay.client.end.title"
	textClientEndAsk       kit.TextID = "relay.client.end.ask"
	textClientEndEffect    kit.TextID = "relay.client.end.effect"
	textClientEnd          kit.TextID = "relay.client.end"

	textKeyClientBoot       kit.TextID = "relay.key.client.boot"
	textClientAtBoot        kit.TextID = "relay.client.boot"
	textClientBootOffer     kit.TextID = "relay.client.boot.offer"
	textClientStartedAtBoot kit.TextID = "relay.client.started.boot"
	textClientBootTitle     kit.TextID = "relay.client.boot.title"
	textClientBootAsk       kit.TextID = "relay.client.boot.ask"
	textClientBootEffect    kit.TextID = "relay.client.boot.effect"
	textClientBoot          kit.TextID = "relay.client.boot.confirm"
	textClientLingerTitle   kit.TextID = "relay.client.linger.title"
	textClientLingerAsk     kit.TextID = "relay.client.linger.ask"
	textClientLingerEffect  kit.TextID = "relay.client.linger.effect"
	textClientRefusedAsk    kit.TextID = "relay.client.refused.ask"
	textClientRefusedEffect kit.TextID = "relay.client.refused.effect"
)

func englishUserClient() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyClientStart:     "start at sign-in",
		textKeyClientEnd:       "stop the client",
		textClientStopped:      "The client does not answer. Start it with {start}.",
		textClientForYou:       "Client for you: %s",
		textClientAtSignIn:     "It starts when you sign in.",
		textClientByHand:       "It does not start by itself.",
		textClientStartUnknown: "The system does not tell whether it starts when you sign in.",
		textClientStarted:      "The client runs and starts whenever you sign in.",
		textClientEnded:        "The client is stopped and does not start any more.",
		textClientEndTitle:     "Stop the client",
		textClientEndAsk:       "Stop the client and no longer start it by itself?",
		textClientEndEffect:    "This machine is not connected to its relay until you start the client again. Its key and its membership stay.",
		textClientEnd:          "Stop",

		textKeyClientBoot:       "start at boot",
		textClientAtBoot:        "It starts when the machine boots.",
		textClientBootOffer:     "Start it when the machine boots with {client.boot}.",
		textClientStartedAtBoot: "The client runs and starts whenever the machine boots.",
		textClientBootTitle:     "Start at boot",
		textClientBootAsk:       "Start your client when the machine boots, also while you are not signed in?",
		textClientBootEffect:    "This enables lingering for your user. It applies to all your services: they start at boot and keep running after you sign out.",
		textClientBoot:          "Enable",
		textClientLingerTitle:   "Lingering",
		textClientLingerAsk:     "Lingering stays enabled for your user, because other services of yours may need it.",
		textClientLingerEffect:  "To switch it off, run:",
		textClientRefusedAsk:    "The system did not let you enable lingering, so the client keeps starting when you sign in.",
		textClientRefusedEffect: "An administrator can enable it with:",
	}
}

func germanUserClient() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyClientStart:     "Bei der Anmeldung starten",
		textKeyClientEnd:       "Client anhalten",
		textClientStopped:      "Der Client antwortet nicht. Starte ihn mit {start}.",
		textClientForYou:       "Client für dich: %s",
		textClientAtSignIn:     "Er startet, wenn du dich anmeldest.",
		textClientByHand:       "Er startet nicht von selbst.",
		textClientStartUnknown: "Das System sagt nicht, ob er bei der Anmeldung startet.",
		textClientStarted:      "Der Client läuft und startet bei jeder Anmeldung.",
		textClientEnded:        "Der Client ist angehalten und startet nicht mehr.",
		textClientEndTitle:     "Client anhalten",
		textClientEndAsk:       "Den Client anhalten und nicht mehr von selbst starten?",
		textClientEndEffect:    "Dieser Rechner ist dann nicht mehr mit seinem Relay verbunden, bis du den Client wieder startest. Schlüssel und Mitgliedschaft bleiben.",
		textClientEnd:          "Anhalten",

		textKeyClientBoot:       "Ab dem Hochfahren starten",
		textClientAtBoot:        "Er startet, wenn der Rechner hochfährt.",
		textClientBootOffer:     "Ab dem Hochfahren starten: {client.boot}.",
		textClientStartedAtBoot: "Der Client läuft und startet bei jedem Hochfahren.",
		textClientBootTitle:     "Ab dem Hochfahren starten",
		textClientBootAsk:       "Deinen Client beim Hochfahren starten, auch während du nicht angemeldet bist?",
		textClientBootEffect:    "Das schaltet Linger für deinen Benutzer ein. Es gilt für alle deine Dienste: Sie starten beim Hochfahren und laufen nach dem Abmelden weiter.",
		textClientBoot:          "Einschalten",
		textClientLingerTitle:   "Linger",
		textClientLingerAsk:     "Linger bleibt für deinen Benutzer eingeschaltet, weil andere deiner Dienste es brauchen können.",
		textClientLingerEffect:  "Zum Ausschalten:",
		textClientRefusedAsk:    "Das System hat dir nicht erlaubt, Linger einzuschalten. Der Client startet weiter bei der Anmeldung.",
		textClientRefusedEffect: "Ein Administrator kann es einschalten mit:",
	}
}
