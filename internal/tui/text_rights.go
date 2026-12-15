package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the pages of the rights.
const (
	textRightsNone        kit.TextID = "relay.rights.none"
	textRightsFailed      kit.TextID = "relay.rights.failed"
	textRightDirection    kit.TextID = "relay.right.direction"
	textRightGiven        kit.TextID = "relay.right.given"
	textRightReceived     kit.TextID = "relay.right.received"
	textRightService      kit.TextID = "relay.right.service"
	textRightOwner        kit.TextID = "relay.right.owner"
	textRightOwnerMachine kit.TextID = "relay.right.owner.machine"
	textRightAllMachines  kit.TextID = "relay.right.machines.all"
	textRightOneMachine   kit.TextID = "relay.right.machines.one"
	textRightCompared     kit.TextID = "relay.right.compared"
	textRightNotCompared  kit.TextID = "relay.right.compared.not"
	textRightSuspicious   kit.TextID = "relay.right.suspicious"
	textRightUnknown      kit.TextID = "relay.right.unknown"
	textRightGive         kit.TextID = "relay.right.give"
	textRightGiveTitle    kit.TextID = "relay.right.give.title"
	textRightServiceHint  kit.TextID = "relay.right.service.hint"
	textRightPersonHint   kit.TextID = "relay.right.person.hint"
	textRightScope        kit.TextID = "relay.right.scope"
	textRightScopeHint    kit.TextID = "relay.right.scope.hint"
	textRightMachineHint  kit.TextID = "relay.right.machine.hint"
	textRightNobody       kit.TextID = "relay.right.nobody"
	textRightDamaged      kit.TextID = "relay.right.damaged"
	textRightNoMachine    kit.TextID = "relay.right.nomachine"
	textRightNotFound     kit.TextID = "relay.right.notfound"
	textRightNotFoundNext kit.TextID = "relay.right.notfound.next"
	textRightNoShare      kit.TextID = "relay.right.noshare"
	textRightRevoke       kit.TextID = "relay.right.revoke"
	textRightRevokeTitle  kit.TextID = "relay.right.revoke.title"
	textRightRevokeAsk    kit.TextID = "relay.right.revoke.ask"
	textRightRevokeEffect kit.TextID = "relay.right.revoke.effect"
	textRightCodeTitle    kit.TextID = "relay.right.code.title"
	textRightCodeAsk      kit.TextID = "relay.right.code.ask"
	textRightCodeEffect   kit.TextID = "relay.right.code.effect"
	textRightCodeDone     kit.TextID = "relay.right.code.done"
	textRightMachineCode  kit.TextID = "relay.right.code.machine"
	textRightCareful      kit.TextID = "relay.right.careful"
	textRightSame         kit.TextID = "relay.right.same"
	textKeyCode           kit.TextID = "relay.key.code"
	textKeyContact        kit.TextID = "relay.key.contact"
	textContactTitle      kit.TextID = "relay.contact.title"
	textContactLead       kit.TextID = "relay.contact.lead"
	textContactEffect     kit.TextID = "relay.contact.effect"
	textContactCode       kit.TextID = "relay.contact.code"
	textContactCopy       kit.TextID = "relay.contact.copy"
	textContactCopyElse   kit.TextID = "relay.contact.copy.else"
	textContactNone       kit.TextID = "relay.contact.none"
	textMemberRights      kit.TextID = "relay.server.rights"
	textMemberRightsNone  kit.TextID = "relay.server.rights.none"
	textMemberRightAsk    kit.TextID = "relay.server.right.ask"
	textMemberRightEffect kit.TextID = "relay.server.right.effect"
)

func englishRights() map[kit.TextID]string {
	return map[kit.TextID]string{
		textRightsNone:        "This machine gave no right and has none. Give one with {new}, or send your contact text from {copy} to whoever wants to give you one.",
		textRightsFailed:      "The rights cannot be read: %s\nTry again with {reload}.",
		textRightDirection:    "Right",
		textRightGiven:        "given to",
		textRightReceived:     "got from",
		textRightService:      "Service",
		textRightOwner:        "Of",
		textRightOwnerMachine: "On",
		textRightAllMachines:  "all machines",
		textRightOneMachine:   "one machine",
		textRightCompared:     "compared",
		textRightNotCompared:  "not compared",
		textRightSuspicious:   "new under a known name!",
		textRightUnknown:      "not at the server",
		textRightGive:         "give a right",
		textRightGiveTitle:    "Give a right",
		textRightServiceHint:  "The shared service that the person may reach.",
		textRightPersonHint:   "Paste the contact text that the person sent you. The name is enough for somebody you see already.",
		textRightScope:        "For",
		textRightScopeHint:    "All machines of the person, also later ones, or a single one.",
		textRightMachineHint:  "Only for one machine: its name or code. Empty means the one that showed the contact text.",
		textRightNobody:       "The person is missing.",
		textRightDamaged:      "This contact text is incomplete or changed. Copy the whole text again.",
		textRightNoMachine:    "Say which machine.",
		textRightNotFound:     "Nobody here is known by that, or the machine is not theirs.",
		textRightNotFoundNext: "Ask the person for a new contact text.",
		textRightNoShare:      "This machine shares nothing yet. Share a service first.",
		textRightRevoke:       "take back",
		textRightRevokeTitle:  "Take a right back",
		textRightRevokeAsk:    "Take the right of %s to reach %s back?",
		textRightRevokeEffect: "Nobody can connect with it any more. Open connections go on.",
		textRightCodeTitle:    "Security code",
		textRightCodeAsk:      "Does %s see this code too?",
		textRightCodeEffect:   "Compare it over another channel, such as a call, to be sure whom you deal with. The right holds either way. The code of the person:",
		textRightCodeDone:     "You compared the code of %s.",
		textRightMachineCode:  "Code of the machine %s:",
		textRightCareful:      "Somebody else, or another machine, was known by this name before. Compare the code before you go on.",
		textRightSame:         "same code",
		textKeyCode:           "code",
		textKeyContact:        "my contact text",
		textContactTitle:      "Contact text",
		textContactLead:       "Send this to whoever wants to give you a right.",
		textContactEffect:     "It only says who you are. It holds no secret and opens nothing.",
		textContactCode:       "Your security code, to compare over another channel:",
		textContactCopy:       "copy",
		textContactCopyElse:   "If pasting gives nothing, use \"qrelay contact\" in the shell.",
		textContactNone:       "There is a contact text once this machine is connected and confirmed.",
		textMemberRights:      "Who may reach which service of whom. Only the owner of a machine gives a right, you can end each.",
		textMemberRightsNone:  "No member has a right yet.",
		textMemberRightAsk:    "Take the right of %s to reach %s of %s back?",
		textMemberRightEffect: "Nobody can connect with it any more, open connections go on. %s can give a new one.",
	}
}

func germanRights() map[kit.TextID]string {
	return map[kit.TextID]string{
		textRightsNone:        "Dieser Rechner hat kein Recht vergeben und keines erhalten. Vergib eines mit {new} oder schicke deinen Kontakttext aus {copy} dem, der dir eines geben will.",
		textRightsFailed:      "Die Rechte lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textRightDirection:    "Recht",
		textRightGiven:        "vergeben an",
		textRightReceived:     "erhalten von",
		textRightService:      "Dienst",
		textRightOwner:        "Von",
		textRightOwnerMachine: "Auf",
		textRightAllMachines:  "alle Rechner",
		textRightOneMachine:   "ein Rechner",
		textRightCompared:     "verglichen",
		textRightNotCompared:  "nicht verglichen",
		textRightSuspicious:   "neu unter bekanntem Namen!",
		textRightUnknown:      "nicht beim Server",
		textRightGive:         "Recht geben",
		textRightGiveTitle:    "Recht geben",
		textRightServiceHint:  "Die Freigabe, die die Person erreichen darf.",
		textRightPersonHint:   "Füge den Kontakttext ein, den dir die Person geschickt hat. Bei jemandem, den du schon siehst, genügt der Name.",
		textRightScope:        "Für",
		textRightScopeHint:    "Alle Rechner der Person, auch spätere, oder ein einzelner.",
		textRightMachineHint:  "Nur für einen Rechner: sein Name oder Code. Leer ist es der, der den Kontakttext gezeigt hat.",
		textRightNobody:       "Die Person fehlt.",
		textRightDamaged:      "Dieser Kontakttext ist unvollständig oder verändert. Kopiere den ganzen Text noch einmal.",
		textRightNoMachine:    "Gib an, welcher Rechner.",
		textRightNotFound:     "Darunter ist hier niemand bekannt, oder der Rechner gehört nicht dazu.",
		textRightNotFoundNext: "Bitte die Person um einen neuen Kontakttext.",
		textRightNoShare:      "Dieser Rechner gibt noch nichts frei. Gib zuerst einen Dienst frei.",
		textRightRevoke:       "Entziehen",
		textRightRevokeTitle:  "Recht entziehen",
		textRightRevokeAsk:    "%s das Recht auf %s entziehen?",
		textRightRevokeEffect: "Niemand kann sich mehr damit verbinden. Offene Verbindungen laufen weiter.",
		textRightCodeTitle:    "Sicherheitscode",
		textRightCodeAsk:      "Sieht %s denselben Code?",
		textRightCodeEffect:   "Vergleiche ihn auf einem anderen Weg, etwa am Telefon, dann weißt du sicher, mit wem du es zu tun hast. Das Recht gilt auch ohne Vergleich. Der Code der Person:",
		textRightCodeDone:     "Du hast den Code von %s verglichen.",
		textRightMachineCode:  "Code des Rechners %s:",
		textRightCareful:      "Unter diesem Namen war vorher jemand anderes oder ein anderer Rechner bekannt. Vergleiche den Code, bevor du weitermachst.",
		textRightSame:         "Gleicher Code",
		textKeyCode:           "Code",
		textKeyContact:        "Mein Kontakttext",
		textContactTitle:      "Kontakttext",
		textContactLead:       "Schicke das dem, der dir ein Recht geben will.",
		textContactEffect:     "Es sagt nur, wer du bist. Es ist kein Geheimnis und öffnet nichts.",
		textContactCode:       "Dein Sicherheitscode, zum Vergleichen auf einem anderen Weg:",
		textContactCopy:       "Kopieren",
		textContactCopyElse:   "Kommt beim Einfügen nichts an, nutze \"qrelay contact\" in der Shell.",
		textContactNone:       "Einen Kontakttext gibt es, sobald dieser Rechner verbunden und bestätigt ist.",
		textMemberRights:      "Wer welchen Dienst bei wem erreichen darf. Ein Recht vergibt nur der Besitzer des Rechners, entziehen kannst du jedes.",
		textMemberRightsNone:  "Noch hat kein Mitglied ein Recht.",
		textMemberRightAsk:    "%s das Recht auf %s von %s entziehen?",
		textMemberRightEffect: "Niemand kann sich mehr damit verbinden, offene Verbindungen laufen weiter. %s kann ein neues vergeben.",
	}
}
