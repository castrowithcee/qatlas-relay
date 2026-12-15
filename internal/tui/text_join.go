package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about joining a relay and confirming new machines.
const (
	textKeyJoin            kit.TextID = "relay.key.join"
	textJoinTitle          kit.TextID = "relay.join.title"
	textJoinLead           kit.TextID = "relay.join.lead"
	textJoinInvitation     kit.TextID = "relay.join.invitation"
	textJoinInvitationHint kit.TextID = "relay.join.invitation.hint"
	textJoinName           kit.TextID = "relay.join.name"
	textJoinNameHint       kit.TextID = "relay.join.name.hint"
	textJoinDamaged        kit.TextID = "relay.join.damaged"
	textJoinBadName        kit.TextID = "relay.join.badname"
	textJoinRefused        kit.TextID = "relay.join.refused"
	textJoinRefusedNext    kit.TextID = "relay.join.refused.next"
	textJoinDone           kit.TextID = "relay.join.done"
	textClientStopped      kit.TextID = "relay.client.stopped"
	textPerson             kit.TextID = "relay.person"
	textOwnCode            kit.TextID = "relay.person.code"
	textUnconfirmed        kit.TextID = "relay.unconfirmed"
	textWaitingMachine     kit.TextID = "relay.waiting"
	textKeyCheck           kit.TextID = "relay.key.check"
	textCheckTitle         kit.TextID = "relay.check.title"
	textCheckAsk           kit.TextID = "relay.check.ask"
	textCheckEffect        kit.TextID = "relay.check.effect"
	textCheckConfirm       kit.TextID = "relay.check.confirm"
	textCheckReject        kit.TextID = "relay.check.reject"
	textCheckLater         kit.TextID = "relay.check.later"
	textCheckConfirmed     kit.TextID = "relay.check.confirmed"
	textCheckRejected      kit.TextID = "relay.check.rejected"
)

func englishJoin() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyJoin:            "join a relay",
		textJoinTitle:          "Join a relay",
		textJoinLead:           "The operator of the relay sends you the invitation.",
		textJoinInvitation:     "Invitation",
		textJoinInvitationHint: "Paste the whole command that you got. It stays hidden.",
		textJoinName:           "Name",
		textJoinNameHint:       "Name that others see for this machine.",
		textJoinDamaged:        "This is no complete invitation. Copy the whole command again.",
		textJoinBadName:        "This is no name for a machine.",
		textJoinRefused:        "The server does not accept this invitation.",
		textJoinRefusedNext:    "It works once and only for some time. Ask the operator of the relay for a new one.",
		textJoinDone:           "This machine belongs to the relay at %s now.",
		textClientStopped:      "The client does not run. Start it with:\nqrelay service run client --mode user",
		textPerson:             "Person: %s",
		textOwnCode:            "Code of this machine: %s",
		textUnconfirmed:        "This machine waits until you confirm it on another machine of yours. Compare the code there with this one:\n%s",
		textWaitingMachine:     "The new machine %s wants to use your rights. Its code is said to be\n%s\nCompare it with the one the new machine shows, then decide with {machine.check}.",
		textKeyCheck:           "check the new machine",
		textCheckTitle:         "New machine",
		textCheckAsk:           "Does the machine %s belong to you?",
		textCheckEffect:        "Once confirmed it uses your rights. Only the code tells it from a foreign one, so compare it with the one the new machine shows itself:",
		textCheckConfirm:       "same code, it is mine",
		textCheckReject:        "reject",
		textCheckLater:         "later",
		textCheckConfirmed:     "The machine is confirmed.",
		textCheckRejected:      "The machine is rejected and removed from the relay.",
	}
}

func germanJoin() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyJoin:            "Relay beitreten",
		textJoinTitle:          "Einem Relay beitreten",
		textJoinLead:           "Die Einladung schickt dir der Betreiber des Relays.",
		textJoinInvitation:     "Einladung",
		textJoinInvitationHint: "Füge den ganzen Befehl ein, den du bekommen hast. Er bleibt verborgen.",
		textJoinName:           "Name",
		textJoinNameHint:       "Name, den andere für diesen Rechner sehen.",
		textJoinDamaged:        "Das ist keine vollständige Einladung. Kopiere den ganzen Befehl noch einmal.",
		textJoinBadName:        "Das ist kein Name für einen Rechner.",
		textJoinRefused:        "Der Server nimmt diese Einladung nicht an.",
		textJoinRefusedNext:    "Sie gilt einmal und nur für einige Zeit. Bitte den Betreiber des Relays um eine neue.",
		textJoinDone:           "Dieser Rechner gehört jetzt zum Relay unter %s.",
		textClientStopped:      "Der Client läuft nicht. Starte ihn mit:\nqrelay service run client --mode user",
		textPerson:             "Person: %s",
		textOwnCode:            "Code dieses Rechners: %s",
		textUnconfirmed:        "Dieser Rechner wartet, bis du ihn auf einem anderen deiner Rechner bestätigst. Vergleiche den Code dort mit diesem:\n%s",
		textWaitingMachine:     "Der neue Rechner %s will deine Rechte nutzen. Sein Code soll sein:\n%s\nVergleiche ihn mit dem, den der neue Rechner zeigt, und entscheide dann mit {machine.check}.",
		textKeyCheck:           "Neuen Rechner prüfen",
		textCheckTitle:         "Neuer Rechner",
		textCheckAsk:           "Gehört der Rechner %s dir?",
		textCheckEffect:        "Bestätigt nutzt er deine Rechte. Nur am Code erkennst du, dass es kein fremder ist. Vergleiche ihn mit dem, den der neue Rechner selbst zeigt:",
		textCheckConfirm:       "Gleicher Code, er gehört mir",
		textCheckReject:        "Ablehnen",
		textCheckLater:         "Später",
		textCheckConfirmed:     "Der Rechner ist bestätigt.",
		textCheckRejected:      "Der Rechner ist abgelehnt und aus dem Relay entfernt.",
	}
}
