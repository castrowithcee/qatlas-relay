package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page of the shared services.
const (
	textSharesNone        kit.TextID = "relay.shares.none"
	textSharesNoClient    kit.TextID = "relay.shares.noclient"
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

	textShareNotAbsolute    kit.TextID = "relay.share.notabsolute"
	textShareNoSockets      kit.TextID = "relay.share.nosockets"
	textShareMissing        kit.TextID = "relay.share.missing"
	textShareNotSocket      kit.TextID = "relay.share.notsocket"
	textShareDenied         kit.TextID = "relay.share.denied"
	textShareUnanswered     kit.TextID = "relay.share.unanswered"
	textShareOtherOwner     kit.TextID = "relay.share.otherowner"
	textSharePowerful       kit.TextID = "relay.share.powerful"
	textSharePowerfulTitle  kit.TextID = "relay.share.powerful.title"
	textSharePowerfulAsk    kit.TextID = "relay.share.powerful.ask"
	textSharePowerfulEffect kit.TextID = "relay.share.powerful.effect"
)

func englishShares() map[kit.TextID]string {
	return map[kit.TextID]string{
		textSharesNone:        "This machine shares nothing.",
		textSharesNoClient:    "The client does not run. Start it to see and change this.",
		textSharesFailed:      "The shared services cannot be read: %s\nTry again with {reload}.",
		textShareName:         "Name",
		textShareNameHint:     "Use lower-case letters, digits and single hyphens, such as ssh or web-2.",
		textShareTarget:       "Target",
		textShareTargetHint:   "Use a port of this machine, such as 22, an address of it with a port, such as 127.0.0.1:22, or under Linux and macOS the absolute path of a Unix socket.",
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

		textShareNotAbsolute:    "This is no absolute path.",
		textShareNoSockets:      "Unix sockets cannot be shared under Windows.",
		textShareMissing:        "There is nothing at this path. The system service under Linux sees no homes, /tmp or /run/user.",
		textShareNotSocket:      "This is no Unix socket.",
		textShareDenied:         "The client may not open this socket. It has to run under the user of the service.",
		textShareUnanswered:     "The socket cannot be opened. Is the service running?",
		textShareOtherOwner:     "Another user than the owner of the socket answers there.",
		textSharePowerful:       "share anyway",
		textSharePowerfulTitle:  "Powerful socket",
		textSharePowerfulAsk:    "Share %s?",
		textSharePowerfulEffect: "Whoever has a right to it has practically root on this machine.",
	}
}

func germanShares() map[kit.TextID]string {
	return map[kit.TextID]string{
		textSharesNone:        "Dieser Rechner gibt nichts frei.",
		textSharesNoClient:    "Der Client läuft nicht. Starte ihn, um das hier zu sehen und zu ändern.",
		textSharesFailed:      "Die Freigaben lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textShareName:         "Name",
		textShareNameHint:     "Nutze Kleinbuchstaben, Ziffern und einzelne Bindestriche, etwa ssh oder web-2.",
		textShareTarget:       "Ziel",
		textShareTargetHint:   "Nutze einen Port dieses Rechners, etwa 22, eine seiner Adressen mit Port, etwa 127.0.0.1:22, oder unter Linux und macOS den absoluten Pfad eines Unix-Sockets.",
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

		textShareNotAbsolute:    "Das ist kein absoluter Pfad.",
		textShareNoSockets:      "Unix-Sockets lassen sich unter Windows nicht freigeben.",
		textShareMissing:        "Unter diesem Pfad liegt nichts. Der Systemdienst sieht unter Linux keine Home-Verzeichnisse, kein /tmp und kein /run/user.",
		textShareNotSocket:      "Das ist kein Unix-Socket.",
		textShareDenied:         "Der Client darf diesen Socket nicht öffnen. Er muss unter dem Benutzer des Dienstes laufen.",
		textShareUnanswered:     "Der Socket lässt sich nicht öffnen. Läuft der Dienst?",
		textShareOtherOwner:     "Dort antwortet ein anderer Benutzer als der Besitzer des Sockets.",
		textSharePowerful:       "Trotzdem freigeben",
		textSharePowerfulTitle:  "Mächtiger Socket",
		textSharePowerfulAsk:    "%s freigeben?",
		textSharePowerfulEffect: "Wer ein Recht daran hat, hat auf diesem Rechner praktisch root.",
	}
}
