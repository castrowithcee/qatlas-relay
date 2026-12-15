package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the automatic updates.
const (
	textAutoOn           kit.TextID = "relay.auto.on"
	textAutoOff          kit.TextID = "relay.auto.off"
	textAutoMissing      kit.TextID = "relay.auto.missing"
	textAutoProblem      kit.TextID = "relay.auto.problem"
	textAutoByHand       kit.TextID = "relay.auto.byhand"
	textAutoWaits        kit.TextID = "relay.auto.waits"
	textAutoCut          kit.TextID = "relay.auto.cut"
	textAutoSoon         kit.TextID = "relay.auto.soon"
	textKeyAuto          kit.TextID = "relay.key.auto"
	textUpdateNeededNow  kit.TextID = "relay.needed.now"
	textUpdateNeededSoon kit.TextID = "relay.needed.soon"
)

func englishAuto() map[kit.TextID]string {
	return map[kit.TextID]string{
		textAutoOn:           "Automatic updates: on",
		textAutoOff:          "Automatic updates: off",
		textAutoMissing:      "The job of the system that installs updates is not set up. Repeat: qrelay service install client|server --mode system",
		textAutoProblem:      "The last attempt to update failed: %s",
		textAutoByHand:       "Install it with: %s",
		textAutoWaits:        "It waits since %s for the end of the connections through this machine.",
		textAutoCut:          "To install it now, which cuts them: %s",
		textAutoSoon:         "It installs itself once no connection runs through this machine.",
		textKeyAuto:          "automatic on/off",
		textUpdateNeededNow:  "UPDATE NEEDED: the server refuses this version.",
		textUpdateNeededSoon: "UPDATE NEEDED SOON: the server will refuse this version.",
	}
}

func germanAuto() map[kit.TextID]string {
	return map[kit.TextID]string{
		textAutoOn:           "Automatische Updates: an",
		textAutoOff:          "Automatische Updates: aus",
		textAutoMissing:      "Der Auftrag des Systems, der Updates installiert, ist nicht eingerichtet. Wiederhole: qrelay service install client|server --mode system",
		textAutoProblem:      "Der letzte Versuch eines Updates schlug fehl: %s",
		textAutoByHand:       "Installiere sie mit: %s",
		textAutoWaits:        "Sie wartet seit %s auf das Ende der Verbindungen über diesen Rechner.",
		textAutoCut:          "Sofort installieren und die Verbindungen trennen: %s",
		textAutoSoon:         "Sie wird installiert, sobald keine Verbindung über diesen Rechner läuft.",
		textKeyAuto:          "Automatik an/aus",
		textUpdateNeededNow:  "UPDATE NÖTIG: Der Server lehnt diese Version ab.",
		textUpdateNeededSoon: "UPDATE BALD NÖTIG: Der Server wird diese Version ablehnen.",
	}
}
