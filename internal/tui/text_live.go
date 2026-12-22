package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page of the connections.
const (
	textLiveMachines     kit.TextID = "relay.live.machines"
	textLiveConnections  kit.TextID = "relay.live.connections"
	textLiveNoMachine    kit.TextID = "relay.live.nomachine"
	textLiveNoConnection kit.TextID = "relay.live.noconnection"
	textLiveNoServer     kit.TextID = "relay.live.noserver"
	textLiveFailed       kit.TextID = "relay.live.failed"
	textLiveSince        kit.TextID = "relay.live.since"
	textLiveFrom         kit.TextID = "relay.live.from"
	textLiveTo           kit.TextID = "relay.live.to"
	textLiveSent         kit.TextID = "relay.live.sent"
	textLiveReceived     kit.TextID = "relay.live.received"
)

func englishLive() map[kit.TextID]string {
	return map[kit.TextID]string{
		textLiveMachines:     "Connected machines",
		textLiveConnections:  "Running connections",
		textLiveNoMachine:    "No machine is connected.",
		textLiveNoConnection: "No connection is running.",
		textLiveNoServer:     "The server does not run. Start it to see its connections.",
		textLiveFailed:       "The connections cannot be read: %s\nTry again with {reload}.",
		textLiveSince:        "Since",
		textLiveFrom:         "From",
		textLiveTo:           "To",
		textLiveSent:         "Sent",
		textLiveReceived:     "Received",
	}
}

func germanLive() map[kit.TextID]string {
	return map[kit.TextID]string{
		textLiveMachines:     "Verbundene Rechner",
		textLiveConnections:  "Laufende Verbindungen",
		textLiveNoMachine:    "Kein Rechner ist verbunden.",
		textLiveNoConnection: "Keine Verbindung läuft.",
		textLiveNoServer:     "Der Server läuft nicht. Starte ihn, um seine Verbindungen zu sehen.",
		textLiveFailed:       "Die Verbindungen lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textLiveSince:        "Seit",
		textLiveFrom:         "Von",
		textLiveTo:           "Zu",
		textLiveSent:         "Gesendet",
		textLiveReceived:     "Empfangen",
	}
}
