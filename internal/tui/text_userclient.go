package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the client of the signed-in user.
const (
	textKeyClient          kit.TextID = "relay.key.client"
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
)

func englishUserClient() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyClient:          "start the client at sign-in or end that",
		textKeyClientStart:     "start at sign-in",
		textKeyClientEnd:       "stop the client",
		textClientStopped:      "The client does not answer. Start it with {set.client}.",
		textClientForYou:       "Client for you: %s",
		textClientAtSignIn:     "It starts when you sign in.",
		textClientByHand:       "It does not start by itself.",
		textClientStartUnknown: "The system does not tell whether it starts when you sign in.",
		textClientStarted:      "The client runs and starts whenever you sign in.",
		textClientEnded:        "The client is stopped and does not start any more.",
		textClientEndTitle:     "Stop the client",
		textClientEndAsk:       "Stop the client and no longer start it when you sign in?",
		textClientEndEffect:    "This machine is not connected to its relay until you start the client again. Its key and its membership stay.",
		textClientEnd:          "Stop",
	}
}

func germanUserClient() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyClient:          "Client bei der Anmeldung starten oder das beenden",
		textKeyClientStart:     "Bei der Anmeldung starten",
		textKeyClientEnd:       "Client anhalten",
		textClientStopped:      "Der Client antwortet nicht. Starte ihn mit {set.client}.",
		textClientForYou:       "Client für dich: %s",
		textClientAtSignIn:     "Er startet, wenn du dich anmeldest.",
		textClientByHand:       "Er startet nicht von selbst.",
		textClientStartUnknown: "Das System sagt nicht, ob er bei der Anmeldung startet.",
		textClientStarted:      "Der Client läuft und startet bei jeder Anmeldung.",
		textClientEnded:        "Der Client ist angehalten und startet nicht mehr.",
		textClientEndTitle:     "Client anhalten",
		textClientEndAsk:       "Den Client anhalten und bei der Anmeldung nicht mehr starten?",
		textClientEndEffect:    "Dieser Rechner ist dann nicht mehr mit seinem Relay verbunden, bis du den Client wieder startest. Schlüssel und Mitgliedschaft bleiben.",
		textClientEnd:          "Anhalten",
	}
}
