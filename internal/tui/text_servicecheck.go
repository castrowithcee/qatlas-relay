package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the check of a service.
const (
	textKeyService          kit.TextID = "relay.key.reach"
	textExplainService      kit.TextID = "relay.explain.reach"
	textIdleService         kit.TextID = "relay.command.idle.reach"
	textCheckRunning        kit.TextID = "relay.reach.running"
	textCheckedAt           kit.TextID = "relay.reach.at"
	textCheckReachable      kit.TextID = "relay.reach.reachable"
	textCheckNoAnswer       kit.TextID = "relay.reach.noanswer"
	textCheckMachineOffline kit.TextID = "relay.reach.machine.offline"
	textCheckClientOffline  kit.TextID = "relay.reach.client.offline"
	textCheckUpdateServer   kit.TextID = "relay.reach.update.server"
	textCheckUpdatePeer     kit.TextID = "relay.reach.update.peer"
)

func englishServiceCheck() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyService:          "check",
		textExplainService:      "Checks once whether the marked service takes connections.",
		textIdleService:         "Mark a share, a right that you received or a port first.",
		textCheckRunning:        "Checking %s ...",
		textCheckedAt:           "Checked at %s:",
		textCheckReachable:      "%s takes connections.",
		textCheckNoAnswer:       "%s does not answer.",
		textCheckMachineOffline: "The machine of %s is not connected to the relay.",
		textCheckClientOffline:  "This client is not connected to the relay, so nothing is known about %s.",
		textCheckUpdateServer:   "%s cannot be checked until the server of the relay is updated.",
		textCheckUpdatePeer:     "%s cannot be checked until qrelay on its machine is updated.",
	}
}

func germanServiceCheck() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyService:          "prüfen",
		textExplainService:      "Prüft einmal, ob der markierte Dienst Verbindungen annimmt.",
		textIdleService:         "Markiere zuerst eine Freigabe, ein erhaltenes Recht oder einen Port.",
		textCheckRunning:        "%s wird geprüft ...",
		textCheckedAt:           "Geprüft um %s:",
		textCheckReachable:      "%s nimmt Verbindungen an.",
		textCheckNoAnswer:       "%s antwortet nicht.",
		textCheckMachineOffline: "Der Rechner von %s ist nicht mit dem Relay verbunden.",
		textCheckClientOffline:  "Dieser Client ist nicht mit dem Relay verbunden, deshalb ist über %s nichts bekannt.",
		textCheckUpdateServer:   "%s lässt sich erst prüfen, wenn der Server des Relays aktualisiert ist.",
		textCheckUpdatePeer:     "%s lässt sich erst prüfen, wenn qrelay auf seinem Rechner aktualisiert ist.",
	}
}
