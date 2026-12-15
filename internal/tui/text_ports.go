package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page of the ports.
const (
	textPageClientPorts  kit.TextID = "relay.page.client.ports"
	textClientPorts      kit.TextID = "relay.client.ports"
	textPortsNone        kit.TextID = "relay.ports.none"
	textPortsFailed      kit.TextID = "relay.ports.failed"
	textPortsUnavailable kit.TextID = "relay.ports.unavailable"
	textPortsNoRight     kit.TextID = "relay.ports.noright"
	textPortAddress      kit.TextID = "relay.port.address"
	textPortTo           kit.TextID = "relay.port.to"
	textPortUser         kit.TextID = "relay.port.user"
	textPortState        kit.TextID = "relay.port.state"
	textPortOpen         kit.TextID = "relay.port.open"
	textPortNotOpen      kit.TextID = "relay.port.notopen"
	textPortRefused      kit.TextID = "relay.port.refused"
	textPortProblem      kit.TextID = "relay.port.problem"
	textPortLast         kit.TextID = "relay.port.last"
	textPortOtherUser    kit.TextID = "relay.port.last.other"
	textPortUnknownUser  kit.TextID = "relay.port.last.unknown"
	textPortUnreachable  kit.TextID = "relay.port.last.unreachable"
	textPortAdd          kit.TextID = "relay.port.add"
	textPortNew          kit.TextID = "relay.port.new"
	textPort             kit.TextID = "relay.port"
	textPortHint         kit.TextID = "relay.port.hint"
	textPortBad          kit.TextID = "relay.port.bad"
	textPortRightHint    kit.TextID = "relay.port.right.hint"
	textPortServiceHint  kit.TextID = "relay.port.service.hint"
	textPortPersonHint   kit.TextID = "relay.port.person.hint"
	textPortMachineHint  kit.TextID = "relay.port.machine.hint"
	textPortOpened       kit.TextID = "relay.port.opened"
	textPortClose        kit.TextID = "relay.port.close"
	textPortCloseAsk     kit.TextID = "relay.port.close.ask"
	textPortCloseEffect  kit.TextID = "relay.port.close.effect"
)

func englishPorts() map[kit.TextID]string {
	return map[kit.TextID]string{
		textPageClientPorts:  "Ports",
		textClientPorts:      "Ports of this machine that lead to services of others. Only the user who opened one gets in, and whoever the right is assigned to.",
		textPortsNone:        "No port is open.",
		textPortsFailed:      "The ports cannot be read: %s\nTry again with {reload}.",
		textPortsUnavailable: "Under Windows a client that runs as a service of the system opens no ports, because it cannot tell which user connects. Use the client for the signed-in user.",
		textPortsNoRight:     "You have no right to a service of another machine yet. Ask its owner for one.",
		textPortAddress:      "Address",
		textPortTo:           "Leads to",
		textPortUser:         "User",
		textPortState:        "State",
		textPortOpen:         "open",
		textPortNotOpen:      "not open",
		textPortRefused:      "open, %d refused",
		textPortProblem:      "%s is not open: %s",
		textPortLast:         "%s turned a connection away at %s.",
		textPortOtherUser:    "The user %s may not use it.",
		textPortUnknownUser:  "The system did not tell which user it was.",
		textPortUnreachable:  "The user %s may use it, but the service was not reached: %s.",
		textPortAdd:          "open port",
		textPortNew:          "Open a port",
		textPort:             "Port",
		textPortHint:         "Use a number from 1 to 65535, or leave this empty to get a free one.",
		textPortBad:          "This is no port.",
		textPortRightHint:    "Choose one of the services that you have a right to.",
		textPortServiceHint:  "Enter the name of the service, such as web.",
		textPortPersonHint:   "Enter the name or the security code of the person who shares it.",
		textPortMachineHint:  "Enter the name or the security code of the machine.",
		textPortOpened:       "%s leads to %s now.",
		textPortClose:        "close port",
		textPortCloseAsk:     "Close %s?",
		textPortCloseEffect:  "Its connections end, and it does not open again.",
	}
}

func germanPorts() map[kit.TextID]string {
	return map[kit.TextID]string{
		textPageClientPorts:  "Ports",
		textClientPorts:      "Ports dieses Rechners, die zu Diensten anderer Rechner führen. Hinein kommt nur der Benutzer, der den Port geöffnet hat, und wem das Recht zugeordnet ist.",
		textPortsNone:        "Kein Port ist offen.",
		textPortsFailed:      "Die Ports lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textPortsUnavailable: "Unter Windows öffnet ein Client, der als Systemdienst läuft, keine Ports, weil er nicht feststellen kann, welcher Benutzer sich verbindet. Nutze den Client für den angemeldeten Benutzer.",
		textPortsNoRight:     "Du hast noch kein Recht an einem Dienst eines anderen Rechners. Bitte den Besitzer darum.",
		textPortAddress:      "Adresse",
		textPortTo:           "Führt zu",
		textPortUser:         "Benutzer",
		textPortState:        "Zustand",
		textPortOpen:         "offen",
		textPortNotOpen:      "nicht offen",
		textPortRefused:      "offen, %d abgewiesen",
		textPortProblem:      "%s ist nicht offen: %s",
		textPortLast:         "%s hat um %s eine Verbindung abgewiesen.",
		textPortOtherUser:    "Der Benutzer %s darf den Port nicht nutzen.",
		textPortUnknownUser:  "Das System hat nicht gesagt, welcher Benutzer es war.",
		textPortUnreachable:  "Der Benutzer %s darf ihn nutzen, aber der Dienst war nicht erreichbar: %s.",
		textPortAdd:          "Port öffnen",
		textPortNew:          "Port öffnen",
		textPort:             "Port",
		textPortHint:         "Nutze eine Zahl von 1 bis 65535 oder lass das Feld leer, um einen freien zu bekommen.",
		textPortBad:          "Das ist kein Port.",
		textPortRightHint:    "Wähle einen der Dienste, an denen du ein Recht hast.",
		textPortServiceHint:  "Gib den Namen des Dienstes ein, etwa web.",
		textPortPersonHint:   "Gib den Namen oder den Sicherheitscode der Person ein, die ihn freigibt.",
		textPortMachineHint:  "Gib den Namen oder den Sicherheitscode des Rechners ein.",
		textPortOpened:       "%s führt jetzt zu %s.",
		textPortClose:        "Port schließen",
		textPortCloseAsk:     "%s schließen?",
		textPortCloseEffect:  "Seine Verbindungen enden, und er öffnet sich nicht wieder.",
	}
}
