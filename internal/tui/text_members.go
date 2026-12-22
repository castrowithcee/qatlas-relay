package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the pages of the members and the invitations.
const (
	textPageServerInvites    kit.TextID = "relay.page.server.invitations"
	textServerInvites        kit.TextID = "relay.server.invitations"
	textManageServer         kit.TextID = "relay.manage.server"
	textManageServerDenied   kit.TextID = "relay.manage.server.denied"
	textMembersNone          kit.TextID = "relay.members.none"
	textMembersNoServer      kit.TextID = "relay.members.noserver"
	textMembersFailed        kit.TextID = "relay.members.failed"
	textMemberPerson         kit.TextID = "relay.member.person"
	textMemberMachine        kit.TextID = "relay.member.machine"
	textMemberState          kit.TextID = "relay.member.state"
	textMemberCode           kit.TextID = "relay.member.code"
	textMemberOnline         kit.TextID = "relay.member.online"
	textMemberOffline        kit.TextID = "relay.member.offline"
	textMemberWaiting        kit.TextID = "relay.member.waiting"
	textInvitesNone          kit.TextID = "relay.invites.none"
	textInvite               kit.TextID = "relay.invite"
	textInviteTitle          kit.TextID = "relay.invite.title"
	textInvitePersonHint     kit.TextID = "relay.invite.person.hint"
	textInviteKind           kit.TextID = "relay.invite.kind"
	textInviteKindHint       kit.TextID = "relay.invite.kind.hint"
	textInviteNew            kit.TextID = "relay.invite.new"
	textInviteAnother        kit.TextID = "relay.invite.another"
	textInviteExpires        kit.TextID = "relay.invite.expires"
	textInviteBadName        kit.TextID = "relay.invite.badname"
	textInviteUnknown        kit.TextID = "relay.invite.unknown"
	textInviteTaken          kit.TextID = "relay.invite.taken"
	textInviteOpen           kit.TextID = "relay.invite.open"
	textInviteMade           kit.TextID = "relay.invite.made"
	textInviteMadeOnce       kit.TextID = "relay.invite.made.once"
	textInviteShell          kit.TextID = "relay.invite.shell"
	textInvitePowerShell     kit.TextID = "relay.invite.powershell"
	textInviteCopyShell      kit.TextID = "relay.invite.copy.shell"
	textInviteCopyPowerShell kit.TextID = "relay.invite.copy.powershell"
	textInviteCopyElse       kit.TextID = "relay.invite.copy.else"
	textInviteWant           kit.TextID = "relay.invite.want"
	textInviteWantHint       kit.TextID = "relay.invite.wanthint"
	textInviteWhom           kit.TextID = "relay.invite.whom"
	textInviteWhomHint       kit.TextID = "relay.invite.whomhint"
	textInviteWhomOperator   kit.TextID = "relay.invite.whomoperator"
	textInviteWants          kit.TextID = "relay.invite.wants"
	textInviteWantsMarked    kit.TextID = "relay.invite.wantsmarked"
	textInviteWantLine       kit.TextID = "relay.invite.wantline"
	textInviteWantAnother    kit.TextID = "relay.invite.wantanother"
	textInviteWantMany       kit.TextID = "relay.invite.wantmany"
	textInviteNoOperator     kit.TextID = "relay.invite.nooperator"
	textJoinRequests         kit.TextID = "relay.join.requests"
	textInviteWithdraw       kit.TextID = "relay.invite.withdraw"
	textInviteWithdrawTitle  kit.TextID = "relay.invite.withdraw.title"
	textInviteWithdrawAsk    kit.TextID = "relay.invite.withdraw.ask"
	textInviteWithdrawEffect kit.TextID = "relay.invite.withdraw.effect"
	textClose                kit.TextID = "relay.close"
)

func englishMembers() map[kit.TextID]string {
	return map[kit.TextID]string{
		textPageServerInvites: "Invitations",
		textServerInvites:     "Open invitations. Each works once, then the person or the machine is a member.",
		textManageServer:      "You may manage this server.",
		textManageServerDenied: "You may not manage this server. Root and the members of the group %s may.\n" +
			"Join the group and sign in again: %s",
		textMembersNone:          "Nobody belongs to this relay yet. Invite the first person with {new}.",
		textMembersNoServer:      "The server does not run. Start it to see and invite members.",
		textMembersFailed:        "The members cannot be read: %s\nTry again with {reload}.",
		textMemberPerson:         "Person",
		textMemberMachine:        "Machine",
		textMemberState:          "State",
		textMemberCode:           "Code",
		textMemberOnline:         "connected",
		textMemberOffline:        "away",
		textMemberWaiting:        "waiting",
		textInvitesNone:          "No invitation is open. Invite somebody with {new}.",
		textInvite:               "invite",
		textInviteTitle:          "Invitation",
		textInvitePersonHint:     "Name that you and others see for the person, such as Ada.",
		textInviteKind:           "For",
		textInviteKindHint:       "Another machine uses the rights of the person once the person has confirmed it.",
		textInviteNew:            "a new person",
		textInviteAnother:        "another machine",
		textInviteExpires:        "Valid until",
		textInviteBadName:        "This is no name for a person.",
		textInviteUnknown:        "No member has this name.",
		textInviteTaken:          "A member has this name already.",
		textInviteOpen:           "This person is invited already.",
		textInviteMade:           "Send one of these commands to %s.",
		textInviteMadeOnce:       "It installs qrelay and joins. It works once, until %s, and is shown only now. Whoever runs it first gets in.",
		textInviteShell:          "Linux, macOS and WSL:",
		textInvitePowerShell:     "Windows, in PowerShell:",
		textInviteCopyShell:      "copy for Linux, macOS",
		textInviteCopyPowerShell: "copy for Windows",
		textInviteCopyElse:       "If pasting gives nothing, use \"qrelay invite add\" in the shell.",
		textInviteWant:           "Asks for",
		textInviteWantHint:       "Services of the new person that you want, such as ssh. Separate several with commas.",
		textInviteWhom:           "Access for",
		textInviteWhomHint:       "Who gets the right once the new person confirms it.",
		textInviteWhomOperator:   "the operator",
		textInviteWants:          "Asks for",
		textInviteWantsMarked:    "The marked invitation asks for:",
		textInviteWantLine:       "%s for %s  %s",
		textInviteWantAnother:    "Only a new person can be asked with an invitation.",
		textInviteWantMany:       "At most %d services go with one invitation.",
		textInviteNoOperator:     "No member is the operator yet. Mark yours on the page Members with {member.operator}, or choose a member.",
		textJoinRequests:         "Requests for access that wait for your answer: %d. Answer them on the page Requests.",
		textInviteWithdraw:       "withdraw",
		textInviteWithdrawTitle:  "Withdraw",
		textInviteWithdrawAsk:    "Withdraw the invitation for %s?",
		textInviteWithdrawEffect: "Nobody can join with it any more.",
		textClose:                "close",
	}
}

func germanMembers() map[kit.TextID]string {
	return map[kit.TextID]string{
		textPageServerInvites: "Einladungen",
		textServerInvites:     "Offene Einladungen. Jede gilt einmal, danach ist die Person oder der Rechner Mitglied.",
		textManageServer:      "Du darfst diesen Server verwalten.",
		textManageServerDenied: "Du darfst diesen Server nicht verwalten. Das dürfen root und die Mitglieder der Gruppe %s.\n" +
			"Tritt der Gruppe bei und melde dich neu an: %s",
		textMembersNone:          "Noch gehört niemand zu diesem Relay. Lade mit {new} die erste Person ein.",
		textMembersNoServer:      "Der Server läuft nicht. Starte ihn, um Mitglieder zu sehen und einzuladen.",
		textMembersFailed:        "Die Mitglieder lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textMemberPerson:         "Person",
		textMemberMachine:        "Rechner",
		textMemberState:          "Zustand",
		textMemberCode:           "Code",
		textMemberOnline:         "verbunden",
		textMemberOffline:        "nicht da",
		textMemberWaiting:        "wartet",
		textInvitesNone:          "Keine Einladung ist offen. Lade mit {new} jemanden ein.",
		textInvite:               "Einladen",
		textInviteTitle:          "Einladung",
		textInvitePersonHint:     "Name, den du und andere für die Person sehen, etwa Ada.",
		textInviteKind:           "Für",
		textInviteKindHint:       "Ein weiterer Rechner nutzt die Rechte der Person, sobald sie ihn bestätigt hat.",
		textInviteNew:            "eine neue Person",
		textInviteAnother:        "einen weiteren Rechner",
		textInviteExpires:        "Gültig bis",
		textInviteBadName:        "Das ist kein Name für eine Person.",
		textInviteUnknown:        "Kein Mitglied hat diesen Namen.",
		textInviteTaken:          "Ein Mitglied hat diesen Namen schon.",
		textInviteOpen:           "Diese Person ist schon eingeladen.",
		textInviteMade:           "Schicke %s einen dieser Befehle.",
		textInviteMadeOnce:       "Er installiert qrelay und tritt bei. Er gilt einmal, bis %s, und steht nur jetzt hier. Hinein kommt, wer ihn zuerst ausführt.",
		textInviteShell:          "Linux, macOS und WSL:",
		textInvitePowerShell:     "Windows, in PowerShell:",
		textInviteCopyShell:      "Für Linux, macOS kopieren",
		textInviteCopyPowerShell: "Für Windows kopieren",
		textInviteCopyElse:       "Kommt beim Einfügen nichts an, nutze \"qrelay invite add\" in der Shell.",
		textInviteWant:           "Bittet um",
		textInviteWantHint:       "Dienste der neuen Person, die du willst, etwa ssh. Trenne mehrere mit Kommas.",
		textInviteWhom:           "Zugriff für",
		textInviteWhomHint:       "Wer das Recht bekommt, sobald die neue Person es bestätigt.",
		textInviteWhomOperator:   "den Betreiber",
		textInviteWants:          "Bittet um",
		textInviteWantsMarked:    "Die markierte Einladung bittet um:",
		textInviteWantLine:       "%s für %s  %s",
		textInviteWantAnother:    "Nur eine neue Person lässt sich mit der Einladung fragen.",
		textInviteWantMany:       "Höchstens %d Dienste gehen mit einer Einladung.",
		textInviteNoOperator:     "Noch ist kein Mitglied der Betreiber. Lege deins auf der Seite Mitglieder mit {member.operator} fest oder wähle ein Mitglied.",
		textJoinRequests:         "Anfragen, die auf deine Antwort warten: %d. Beantworte sie auf der Seite Anfragen.",
		textInviteWithdraw:       "Zurückziehen",
		textInviteWithdrawTitle:  "Zurückziehen",
		textInviteWithdrawAsk:    "Einladung für %s zurückziehen?",
		textInviteWithdrawEffect: "Niemand kann mehr damit beitreten.",
		textClose:                "Schließen",
	}
}
