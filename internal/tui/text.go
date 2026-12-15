package tui

import (
	"maps"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the program. The IDs are stable and untranslated; a text names the key of an action as "{action}",
// so a rebinding shows in every text.
const (
	textProduct kit.TextID = "relay.product"

	textAreaClient kit.TextID = "relay.area.client"
	textAreaServer kit.TextID = "relay.area.server"

	textPageStart             kit.TextID = "relay.page.start"
	textPageClientStatus      kit.TextID = "relay.page.client.status"
	textPageClientShares      kit.TextID = "relay.page.client.shares"
	textPageClientRights      kit.TextID = "relay.page.client.rights"
	textPageUpdates           kit.TextID = "relay.page.updates"
	textPageServerMembers     kit.TextID = "relay.page.server.members"
	textPageServerGroups      kit.TextID = "relay.page.server.groups"
	textPageServerConnections kit.TextID = "relay.page.server.connections"
	textPageServerOperation   kit.TextID = "relay.page.server.operation"

	textStart             kit.TextID = "relay.start"
	textClientStatus      kit.TextID = "relay.client.status"
	textClientShares      kit.TextID = "relay.client.shares"
	textClientRights      kit.TextID = "relay.client.rights"
	textServerMembers     kit.TextID = "relay.server.members"
	textServerGroups      kit.TextID = "relay.server.groups"
	textServerConnections kit.TextID = "relay.server.connections"
	textServerOperation   kit.TextID = "relay.server.operation"

	textService             kit.TextID = "relay.service"
	textServiceRunning      kit.TextID = "relay.service.running"
	textServiceStarting     kit.TextID = "relay.service.starting"
	textServiceStopped      kit.TextID = "relay.service.stopped"
	textServiceFailed       kit.TextID = "relay.service.failed"
	textServiceNotInstalled kit.TextID = "relay.service.notinstalled"
	textServiceUnknown      kit.TextID = "relay.service.unknown"
	textManage              kit.TextID = "relay.manage"
	textManageDenied        kit.TextID = "relay.manage.denied"
	textManageDeniedWindows kit.TextID = "relay.manage.denied.windows"

	textKeyPage     kit.TextID = "relay.key.page"
	textKeyTheme    kit.TextID = "relay.key.theme"
	textKeyLanguage kit.TextID = "relay.key.language"
	textHintStep    kit.TextID = "relay.hint.step"

	textStatusTheme    kit.TextID = "relay.status.theme"
	textStatusLanguage kit.TextID = "relay.status.language"
	textLanguageName   kit.TextID = "relay.language.name"
	textTooSmall       kit.TextID = "relay.toosmall"
)

// catalog returns the texts of the program in English and German.
func catalog() i18n.Catalogs[kit.TextID] {
	return i18n.Catalogs[kit.TextID]{
		i18n.English: merged(english(), englishAuto(), englishUpdates(), englishConnection(), englishSetup(), englishShares(), englishMembers(), englishJoin(), englishRights(), englishPorts(), englishLocalUsers(), englishGroups(), englishMove(), englishUserClient(), englishSwitch(), englishLeave()),
		i18n.German:  merged(german(), germanAuto(), germanUpdates(), germanConnection(), germanSetup(), germanShares(), germanMembers(), germanJoin(), germanRights(), germanPorts(), germanLocalUsers(), germanGroups(), germanMove(), germanUserClient(), germanSwitch(), germanLeave()),
	}
}

func merged(parts ...map[kit.TextID]string) map[kit.TextID]string {
	all := map[kit.TextID]string{}
	for _, part := range parts {
		maps.Copy(all, part)
	}
	return all
}

func english() map[kit.TextID]string {
	return map[kit.TextID]string{
		textProduct:    "Qatlas Relay",
		textAreaClient: "Client",
		textAreaServer: "Server",

		textPageStart:             "Start",
		textPageClientStatus:      "Status",
		textPageClientShares:      "Shared services",
		textPageClientRights:      "Rights",
		textPageUpdates:           "Updates",
		textPageServerMembers:     "Members",
		textPageServerGroups:      "Groups",
		textPageServerConnections: "Connections",
		textPageServerOperation:   "Operation",

		textStart: "No role is set up on this machine yet.\n\n" +
			"Client: connects this machine to a relay, shares the services you choose and reaches what others share with you.\n\n" +
			"Server: runs the relay itself. It admits the members and connects their machines without seeing any content.\n\n" +
			"Most machines are clients: join a relay with {relay.join} once you have an invitation. A relay needs one server.",
		textClientStatus:      "Here you will see whether this machine is connected to its relay.",
		textClientShares:      "Services of this machine that others can reach once you give them the right.",
		textClientRights:      "Who may reach which service of this machine, and what this machine may reach on others.",
		textServerMembers:     "The members of this relay and their machines. People compare the codes to be sure whom they deal with. See who may reach what with {enter}.",
		textServerGroups:      "Groups of members, such as customers or family. No right hangs on one. Members see each other only in a visible group.",
		textServerConnections: "Here you will see who is connected to whom at the moment, never the content.",
		textServerOperation:   "Here you will see how this server is reached: behind a reverse proxy or directly on port 443.",

		textService:             "System service: %s",
		textServiceRunning:      "running",
		textServiceStarting:     "starting",
		textServiceStopped:      "stopped",
		textServiceFailed:       "failed",
		textServiceNotInstalled: "not set up",
		textServiceUnknown:      "unknown",
		textManage:              "You may manage this client.",
		textManageDenied: "You may not manage this client. Root and the members of the group %s may.\n" +
			"Join the group and sign in again: %s",
		textManageDeniedWindows: "You may not manage this client. Administrators and the members of the group %s may.\n" +
			"Join the group in a terminal opened with \"Run as administrator\" and sign in again: %s",

		textKeyPage:     "open page",
		textKeyTheme:    "switch theme",
		textKeyLanguage: "switch language",
		textHintStep:    "change page",

		textStatusTheme:    "theme: %s",
		textStatusLanguage: "language: %s",
		textLanguageName:   "English",
		textTooSmall:       "The terminal is too small.",
	}
}

func german() map[kit.TextID]string {
	return map[kit.TextID]string{
		textProduct:    "Qatlas Relay",
		textAreaClient: "Client",
		textAreaServer: "Server",

		textPageStart:             "Start",
		textPageClientStatus:      "Status",
		textPageClientShares:      "Freigaben",
		textPageClientRights:      "Rechte",
		textPageUpdates:           "Updates",
		textPageServerMembers:     "Mitglieder",
		textPageServerGroups:      "Gruppen",
		textPageServerConnections: "Verbindungen",
		textPageServerOperation:   "Betriebsart",

		textStart: "Auf diesem Rechner ist noch keine Rolle eingerichtet.\n\n" +
			"Client: verbindet diesen Rechner mit einem Relay, gibt die Dienste frei, die du auswählst, und erreicht, was andere für dich freigeben.\n\n" +
			"Server: betreibt das Relay selbst. Er lässt die Mitglieder hinein und verbindet ihre Rechner, ohne Inhalte zu sehen.\n\n" +
			"Die meisten Rechner sind Clients: Tritt mit {relay.join} einem Relay bei, sobald du eine Einladung hast. Ein Relay braucht einen Server.",
		textClientStatus:      "Hier siehst du künftig, ob dieser Rechner mit seinem Relay verbunden ist.",
		textClientShares:      "Dienste dieses Rechners, die andere erreichen, sobald du ihnen das Recht gibst.",
		textClientRights:      "Wer welchen Dienst dieses Rechners erreichen darf und was dieser Rechner bei anderen erreicht.",
		textServerMembers:     "Die Mitglieder dieses Relays und ihre Rechner. Am Code erkennen Menschen sicher, mit wem sie es zu tun haben. Wer was erreichen darf, siehst du mit {enter}.",
		textServerGroups:      "Gruppen von Mitgliedern, etwa Kunden oder Familie. An keiner hängt ein Recht. Nur in einer sichtbaren Gruppe sehen Mitglieder einander.",
		textServerConnections: "Hier siehst du künftig, wer gerade mit wem verbunden ist, nie die Inhalte.",
		textServerOperation:   "Hier siehst du künftig, wie dieser Server erreichbar ist: hinter einem Reverse Proxy oder direkt auf Port 443.",

		textService:             "Systemdienst: %s",
		textServiceRunning:      "läuft",
		textServiceStarting:     "startet",
		textServiceStopped:      "angehalten",
		textServiceFailed:       "fehlgeschlagen",
		textServiceNotInstalled: "nicht eingerichtet",
		textServiceUnknown:      "unbekannt",
		textManage:              "Du darfst diesen Client verwalten.",
		textManageDenied: "Du darfst diesen Client nicht verwalten. Das dürfen root und die Mitglieder der Gruppe %s.\n" +
			"Tritt der Gruppe bei und melde dich neu an: %s",
		textManageDeniedWindows: "Du darfst diesen Client nicht verwalten. Das dürfen Administratoren und die Mitglieder der Gruppe %s.\n" +
			"Tritt der Gruppe in einem Terminal bei, das du mit „Als Administrator ausführen“ öffnest, und melde dich neu an: %s",

		textKeyPage:     "Seite öffnen",
		textKeyTheme:    "Farben wechseln",
		textKeyLanguage: "Sprache wechseln",
		textHintStep:    "Seite wechseln",

		textStatusTheme:    "Farben: %s",
		textStatusLanguage: "Sprache: %s",
		textLanguageName:   "Deutsch",
		textTooSmall:       "Das Terminal ist zu klein.",
	}
}
