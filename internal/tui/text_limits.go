package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the limits of the members.
const (
	textLimitColumn               kit.TextID = "relay.limit.column"
	textLimitCount                kit.TextID = "relay.limit.count"
	textLimitSet                  kit.TextID = "relay.limit.set"
	textLimitSetAll               kit.TextID = "relay.limit.set.all"
	textLimitTitle                kit.TextID = "relay.limit.title"
	textLimitAllTitle             kit.TextID = "relay.limit.all.title"
	textLimitSpeed                kit.TextID = "relay.limit.speed"
	textLimitSpeedHint            kit.TextID = "relay.limit.speed.hint"
	textLimitSpeedValue           kit.TextID = "relay.limit.speed.value"
	textLimitSpeedValueHint       kit.TextID = "relay.limit.speed.value.hint"
	textLimitConnections          kit.TextID = "relay.limit.connections"
	textLimitConnectionsHint      kit.TextID = "relay.limit.connections.hint"
	textLimitConnectionsValue     kit.TextID = "relay.limit.connections.value"
	textLimitConnectionsValueHint kit.TextID = "relay.limit.connections.value.hint"
	textLimitDefault              kit.TextID = "relay.limit.default"
	textLimitNone                 kit.TextID = "relay.limit.none"
	textLimitOwn                  kit.TextID = "relay.limit.own"
	textLimitSave                 kit.TextID = "relay.limit.save"
	textLimitBadSpeed             kit.TextID = "relay.limit.bad.speed"
	textLimitBadConnections       kit.TextID = "relay.limit.bad.connections"
	textLimitUnused               kit.TextID = "relay.limit.unused"
)

func englishLimits() map[kit.TextID]string {
	return map[kit.TextID]string{
		textLimitColumn:               "Limit",
		textLimitCount:                "%d×",
		textLimitSet:                  "limit",
		textLimitSetAll:               "limit for all",
		textLimitTitle:                "Limit of a member",
		textLimitAllTitle:             "Limit for all",
		textLimitSpeed:                "Speed",
		textLimitSpeedHint:            "On all machines together, in both directions.",
		textLimitSpeedValue:           "Per second",
		textLimitSpeedValueHint:       "Such as 500KiB or 2MiB, at least 1KiB.",
		textLimitConnections:          "Connections",
		textLimitConnectionsHint:      "To services at the same time, on all machines together.",
		textLimitConnectionsValue:     "At most",
		textLimitConnectionsValueHint: "A number from 1.",
		textLimitDefault:              "default (%s)",
		textLimitNone:                 "no limit",
		textLimitOwn:                  "a value",
		textLimitSave:                 "save",
		textLimitBadSpeed:             "Write a speed from 1KiB to 1024GiB, such as 500KiB or 2MiB.",
		textLimitBadConnections:       "Write a number of connections from 1 to 1048576.",
		textLimitUnused:               "Choose \"a value\" above to use this, or empty the field.",
	}
}

func germanLimits() map[kit.TextID]string {
	return map[kit.TextID]string{
		textLimitColumn:               "Grenze",
		textLimitCount:                "%d×",
		textLimitSet:                  "Grenze",
		textLimitSetAll:               "Grenze für alle",
		textLimitTitle:                "Grenze eines Mitglieds",
		textLimitAllTitle:             "Grenze für alle",
		textLimitSpeed:                "Tempo",
		textLimitSpeedHint:            "Auf allen Rechnern zusammen, in beide Richtungen.",
		textLimitSpeedValue:           "Je Sekunde",
		textLimitSpeedValueHint:       "Etwa 500KiB oder 2MiB, mindestens 1KiB.",
		textLimitConnections:          "Verbindungen",
		textLimitConnectionsHint:      "Zu Diensten zur selben Zeit, auf allen Rechnern zusammen.",
		textLimitConnectionsValue:     "Höchstens",
		textLimitConnectionsValueHint: "Eine Zahl ab 1.",
		textLimitDefault:              "Vorgabe (%s)",
		textLimitNone:                 "ohne Grenze",
		textLimitOwn:                  "ein Wert",
		textLimitSave:                 "Speichern",
		textLimitBadSpeed:             "Schreibe ein Tempo von 1KiB bis 1024GiB, etwa 500KiB oder 2MiB.",
		textLimitBadConnections:       "Schreibe eine Zahl von Verbindungen von 1 bis 1048576.",
		textLimitUnused:               "Wähle oben „ein Wert“, damit er gilt, oder leere das Feld.",
	}
}
