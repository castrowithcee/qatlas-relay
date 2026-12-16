package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the pages of the updates.
const (
	textUpdatesRunning      kit.TextID = "relay.updates.running"
	textUpdatesLoading      kit.TextID = "relay.updates.loading"
	textUpdatesAvailable    kit.TextID = "relay.updates.available"
	textUpdatesNewest       kit.TextID = "relay.updates.newest"
	textUpdatesNone         kit.TextID = "relay.updates.none"
	textUpdatesDevelopment  kit.TextID = "relay.updates.development"
	textUpdatesFailed       kit.TextID = "relay.updates.failed"
	textUpdatesInstalling   kit.TextID = "relay.updates.installing"
	textUpdatesDone         kit.TextID = "relay.updates.done"
	textUpdatesReplaced     kit.TextID = "relay.updates.replaced"
	textUpdatesNotFound     kit.TextID = "relay.updates.notfound"
	textUpdatesUnfinished   kit.TextID = "relay.updates.unfinished"
	textUpdatesVersion      kit.TextID = "relay.updates.version"
	textUpdatesNote         kit.TextID = "relay.updates.note"
	textUpdatesInstalled    kit.TextID = "relay.updates.installed"
	textUpdatesNewer        kit.TextID = "relay.updates.newer"
	textUpdatesOlder        kit.TextID = "relay.updates.older"
	textUpdatesCandidate    kit.TextID = "relay.updates.candidate"
	textUpdatesAskTitle     kit.TextID = "relay.updates.ask.title"
	textUpdatesAsk          kit.TextID = "relay.updates.ask"
	textUpdatesAskReplaces  kit.TextID = "relay.updates.ask.replaces"
	textUpdatesAskOlder     kit.TextID = "relay.updates.ask.older"
	textUpdatesAskCandidate kit.TextID = "relay.updates.ask.candidate"
	textUpdatesAskOthers    kit.TextID = "relay.updates.ask.others"
	textUpdatesInstall      kit.TextID = "relay.updates.install"
	textCancel              kit.TextID = "relay.cancel"
)

func englishUpdates() map[kit.TextID]string {
	return map[kit.TextID]string{
		textUpdatesRunning:      "Installed: %s",
		textUpdatesLoading:      "Looking for releases ...",
		textUpdatesAvailable:    "A newer version is available: %s",
		textUpdatesNewest:       "This is the newest version.",
		textUpdatesNone:         "No release can be installed.",
		textUpdatesDevelopment:  "A development build cannot update itself. Install a release first.",
		textUpdatesFailed:       "The releases cannot be read: %s\nTry again with {reload}.",
		textUpdatesInstalling:   "Downloading, checking and installing %s ...",
		textUpdatesDone:         "Version %s is installed.\nQuit with {quit} and start qrelay again to use it.",
		textUpdatesReplaced:     "Another qrelay was installed in the meantime.\nQuit with {quit} and start qrelay again to use it.",
		textUpdatesNotFound:     "The releases cannot be read: %s",
		textUpdatesUnfinished:   "A step after the installation failed: %s\nRun \"qrelay update migrate\" and restart the service.",
		textUpdatesVersion:      "Version",
		textUpdatesNote:         "Note",
		textUpdatesInstalled:    "installed",
		textUpdatesNewer:        "newer",
		textUpdatesOlder:        "older",
		textUpdatesCandidate:    "release candidate",
		textUpdatesAskTitle:     "Update",
		textUpdatesAsk:          "Install version %s?",
		textUpdatesAskReplaces:  "It replaces version %s.",
		textUpdatesAskOlder:     "This is an older version than the one running.",
		textUpdatesAskCandidate: "This is a release candidate for trying out.",
		textUpdatesAskOthers:    "Other running qrelay processes (%d) keep the old version until they restart.",
		textUpdatesInstall:      "install",
		textCancel:              "cancel",
	}
}

func germanUpdates() map[kit.TextID]string {
	return map[kit.TextID]string{
		textUpdatesRunning:      "Installiert: %s",
		textUpdatesLoading:      "Suche nach Versionen ...",
		textUpdatesAvailable:    "Eine neuere Version ist verfügbar: %s",
		textUpdatesNewest:       "Das ist die neueste Version.",
		textUpdatesNone:         "Es gibt keine Version zum Installieren.",
		textUpdatesDevelopment:  "Ein Entwicklungsstand kann sich nicht selbst aktualisieren. Installiere zuerst ein Release.",
		textUpdatesFailed:       "Die Versionen lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textUpdatesInstalling:   "%s wird geladen, geprüft und installiert ...",
		textUpdatesDone:         "Version %s ist installiert.\nBeende mit {quit} und starte qrelay neu, um sie zu nutzen.",
		textUpdatesReplaced:     "Inzwischen wurde ein anderes qrelay installiert.\nBeende mit {quit} und starte qrelay neu, um es zu nutzen.",
		textUpdatesNotFound:     "Die Versionen lassen sich nicht lesen: %s",
		textUpdatesUnfinished:   "Ein Schritt nach der Installation schlug fehl: %s\nFühre \"qrelay update migrate\" aus und starte den Dienst neu.",
		textUpdatesVersion:      "Version",
		textUpdatesNote:         "Hinweis",
		textUpdatesInstalled:    "installiert",
		textUpdatesNewer:        "neuer",
		textUpdatesOlder:        "älter",
		textUpdatesCandidate:    "Vorabversion",
		textUpdatesAskTitle:     "Update",
		textUpdatesAsk:          "Version %s installieren?",
		textUpdatesAskReplaces:  "Sie ersetzt Version %s.",
		textUpdatesAskOlder:     "Das ist eine ältere Version als die laufende.",
		textUpdatesAskCandidate: "Das ist eine Vorabversion zum Ausprobieren.",
		textUpdatesAskOthers:    "Weitere laufende qrelay-Prozesse (%d) behalten die alte Version bis zu ihrem Neustart.",
		textUpdatesInstall:      "Installieren",
		textCancel:              "Abbrechen",
	}
}
