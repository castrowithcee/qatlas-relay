package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page of the shared services.
const (
	textSharesNone        kit.TextID = "relay.shares.none"
	textSharesNoClient    kit.TextID = "relay.shares.noclient"
	textSharesNoChannel   kit.TextID = "relay.shares.nochannel"
	textSharesFailed      kit.TextID = "relay.shares.failed"
	textShareName         kit.TextID = "relay.share.name"
	textShareNameHint     kit.TextID = "relay.share.name.hint"
	textShareTarget       kit.TextID = "relay.share.target"
	textShareTargetHint   kit.TextID = "relay.share.target.hint"
	textShareAdd          kit.TextID = "relay.share.add"
	textShareNew          kit.TextID = "relay.share.new"
	textShareChange       kit.TextID = "relay.share.change"
	textShareRemove       kit.TextID = "relay.share.remove"
	textShareRemoveTitle  kit.TextID = "relay.share.remove.title"
	textShareRemoveAsk    kit.TextID = "relay.share.remove.ask"
	textShareRemoveEffect kit.TextID = "relay.share.remove.effect"
	textShareBadName      kit.TextID = "relay.share.badname"
	textShareBadTarget    kit.TextID = "relay.share.badtarget"
	textShareElsewhere    kit.TextID = "relay.share.elsewhere"
	textShareTaken        kit.TextID = "relay.share.taken"
	textShareTakenNext    kit.TextID = "relay.share.taken.next"
)

func englishShares() map[kit.TextID]string {
	return map[kit.TextID]string{
		textSharesNone:        "This machine shares nothing.",
		textSharesNoClient:    "The client does not run. Start it to see and change what it shares.",
		textSharesNoChannel:   "A client that runs as a service of the system can be managed only under Linux so far.",
		textSharesFailed:      "The shared services cannot be read: %s\nTry again with {reload}.",
		textShareName:         "Name",
		textShareNameHint:     "Use lower-case letters, digits and single hyphens, such as ssh or web-2.",
		textShareTarget:       "Target",
		textShareTargetHint:   "Use a port of this machine, such as 22, or an address of it with a port, such as 127.0.0.1:22.",
		textShareAdd:          "share",
		textShareNew:          "Share a service",
		textShareChange:       "Change the target",
		textShareRemove:       "stop sharing",
		textShareRemoveTitle:  "Stop sharing",
		textShareRemoveAsk:    "Stop sharing %s?",
		textShareRemoveEffect: "Nobody can connect to it any more. Open connections go on.",
		textShareBadName:      "This is no name for a shared service.",
		textShareBadTarget:    "This is no target.",
		textShareElsewhere:    "This is no address of this machine.",
		textShareTaken:        "A service is already shared under this name.",
		textShareTakenNext:    "Use another name, or change the target of that one.",
	}
}

func germanShares() map[kit.TextID]string {
	return map[kit.TextID]string{
		textSharesNone:        "Dieser Rechner gibt nichts frei.",
		textSharesNoClient:    "Der Client läuft nicht. Starte ihn, um Freigaben zu sehen und zu ändern.",
		textSharesNoChannel:   "Ein Client, der als Systemdienst läuft, lässt sich bisher nur unter Linux verwalten.",
		textSharesFailed:      "Die Freigaben lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textShareName:         "Name",
		textShareNameHint:     "Nutze Kleinbuchstaben, Ziffern und einzelne Bindestriche, etwa ssh oder web-2.",
		textShareTarget:       "Ziel",
		textShareTargetHint:   "Nutze einen Port dieses Rechners, etwa 22, oder eine seiner Adressen mit Port, etwa 127.0.0.1:22.",
		textShareAdd:          "Freigeben",
		textShareNew:          "Dienst freigeben",
		textShareChange:       "Ziel ändern",
		textShareRemove:       "Freigabe beenden",
		textShareRemoveTitle:  "Freigabe beenden",
		textShareRemoveAsk:    "Freigabe %s beenden?",
		textShareRemoveEffect: "Niemand kann sich mehr damit verbinden. Offene Verbindungen laufen weiter.",
		textShareBadName:      "Das ist kein Name für eine Freigabe.",
		textShareBadTarget:    "Das ist kein Ziel.",
		textShareElsewhere:    "Das ist keine Adresse dieses Rechners.",
		textShareTaken:        "Unter diesem Namen ist schon ein Dienst freigegeben.",
		textShareTakenNext:    "Nutze einen anderen Namen oder ändere das Ziel der vorhandenen Freigabe.",
	}
}
