package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the connection of the client.
const (
	textConnectionUnset      kit.TextID = "relay.connection.unset"
	textConnectionConnected  kit.TextID = "relay.connection.connected"
	textConnectionAddress    kit.TextID = "relay.connection.address"
	textConnectionConnecting kit.TextID = "relay.connection.connecting"
	textConnectionLost       kit.TextID = "relay.connection.lost"
	textConnectionRetry      kit.TextID = "relay.connection.retry"
	textProblemUnreachable   kit.TextID = "relay.problem.unreachable"
	textProblemWrongServer   kit.TextID = "relay.problem.wrongserver"
	textProblemNotAdmitted   kit.TextID = "relay.problem.notadmitted"
	textProblemTooMany       kit.TextID = "relay.problem.toomany"
	textProblemClientTooOld  kit.TextID = "relay.problem.clienttooold"
	textProblemServerTooOld  kit.TextID = "relay.problem.servertooold"
	textNeededRelease        kit.TextID = "relay.problem.neededrelease"
	textProblemReplaced      kit.TextID = "relay.problem.replaced"
	textProblemRemoved       kit.TextID = "relay.problem.removed"
	textProblemStopping      kit.TextID = "relay.problem.stopping"
	textProblemOther         kit.TextID = "relay.problem.other"
)

func englishConnection() map[kit.TextID]string {
	return map[kit.TextID]string{
		textConnectionUnset:      "This client belongs to no relay yet. Join one with {relay.join}.",
		textConnectionConnected:  "Connected to %s.",
		textConnectionAddress:    "Address: %s",
		textConnectionConnecting: "Connecting to %s ...",
		textConnectionLost:       "Not connected to %s.",
		textConnectionRetry:      "Next attempt at %s.",
		textProblemUnreachable:   "The server cannot be reached: %s",
		textProblemWrongServer:   "Another server than the one this machine joined answers at the address.",
		textProblemNotAdmitted:   "The server does not admit this machine.",
		textProblemTooMany:       "The server asks to wait after too many failed attempts.",
		textProblemClientTooOld:  "This qrelay is too old for the server. Update it.",
		textProblemServerTooOld:  "The server is too old for this qrelay. Ask its operator to update it.",
		textNeededRelease:        "Needed: release %s or newer.",
		textProblemReplaced:      "Another connection with the key of this machine replaced this one. Does a copy of this machine run?",
		textProblemRemoved:       "This machine was removed from the relay.",
		textProblemStopping:      "The server stops or restarts.",
		textProblemOther:         "The server refused the connection: %s",
	}
}

func germanConnection() map[kit.TextID]string {
	return map[kit.TextID]string{
		textConnectionUnset:      "Dieser Client gehört noch zu keinem Relay. Tritt mit {relay.join} einem bei.",
		textConnectionConnected:  "Verbunden mit %s.",
		textConnectionAddress:    "Adresse: %s",
		textConnectionConnecting: "Verbindet sich mit %s ...",
		textConnectionLost:       "Nicht verbunden mit %s.",
		textConnectionRetry:      "Nächster Versuch um %s.",
		textProblemUnreachable:   "Der Server ist nicht erreichbar: %s",
		textProblemWrongServer:   "Unter der Adresse antwortet ein anderer Server als der, dem dieser Rechner beigetreten ist.",
		textProblemNotAdmitted:   "Der Server lässt diesen Rechner nicht zu.",
		textProblemTooMany:       "Der Server verlangt nach zu vielen Fehlversuchen eine Wartezeit.",
		textProblemClientTooOld:  "Dieses qrelay ist zu alt für den Server. Aktualisiere es.",
		textProblemServerTooOld:  "Der Server ist zu alt für dieses qrelay. Bitte seinen Betreiber um ein Update.",
		textNeededRelease:        "Nötig: Release %s oder neuer.",
		textProblemReplaced:      "Eine andere Verbindung mit dem Schlüssel dieses Rechners hat diese ersetzt. Läuft eine Kopie dieses Rechners?",
		textProblemRemoved:       "Dieser Rechner wurde aus dem Relay entfernt.",
		textProblemStopping:      "Der Server hält an oder startet neu.",
		textProblemOther:         "Der Server hat die Verbindung abgelehnt: %s",
	}
}
