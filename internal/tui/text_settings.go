package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the settings; the fields have theirs from the kit.
const (
	textSettingsLead   kit.TextID = "relay.settings.lead"
	textSettingsChange kit.TextID = "relay.settings.change"
	textSettingsFirst  kit.TextID = "relay.settings.first"
)

func englishSettings() map[kit.TextID]string {
	return map[kit.TextID]string{
		textSettingsLead:   "These settings apply to this interface, for you on this device.",
		textSettingsChange: "change settings",
		textSettingsFirst:  "first page",
	}
}

func germanSettings() map[kit.TextID]string {
	return map[kit.TextID]string{
		textSettingsLead:   "Diese Einstellungen gelten für diese Oberfläche, für dich auf diesem Gerät.",
		textSettingsChange: "Einstellungen ändern",
		textSettingsFirst:  "erste Seite",
	}
}
