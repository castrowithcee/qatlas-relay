package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page of the requests for access.
const (
	textPageClientRequests  kit.TextID = "relay.page.client.requests"
	textClientRequests      kit.TextID = "relay.client.requests"
	textRequestsNone        kit.TextID = "relay.requests.none"
	textRequestsFailed      kit.TextID = "relay.requests.failed"
	textRequestsUpdate      kit.TextID = "relay.requests.update"
	textRequestsUnconfirmed kit.TextID = "relay.requests.unconfirmed"
	textRequestDirection    kit.TextID = "relay.request.direction"
	textRequestMade         kit.TextID = "relay.request.made"
	textRequestReceived     kit.TextID = "relay.request.received"
	textRequestFor          kit.TextID = "relay.request.for"
	textRequestState        kit.TextID = "relay.request.state"
	textRequestExpires      kit.TextID = "relay.request.expires"
	textRequestOpen         kit.TextID = "relay.request.open"
	textRequestFulfilled    kit.TextID = "relay.request.fulfilled"
	textRequestDeclined     kit.TextID = "relay.request.declined"
	textRequestWithdrawn    kit.TextID = "relay.request.withdrawn"
	textRequestExpired      kit.TextID = "relay.request.expired"
	textRequestAsk          kit.TextID = "relay.request.ask"
	textRequestShow         kit.TextID = "relay.request.show"
	textRequestAnswer       kit.TextID = "relay.request.answer"
	textRequestDecline      kit.TextID = "relay.request.decline"
	textRequestWithdraw     kit.TextID = "relay.request.withdraw"
	textRequestTitle        kit.TextID = "relay.request.title"
	textRequestAskTitle     kit.TextID = "relay.request.ask.title"
	textRequestAsked        kit.TextID = "relay.request.asked"
	textRequestNobody       kit.TextID = "relay.request.nobody"
	textRequestPersonHint   kit.TextID = "relay.request.person.hint"
	textRequestForHint      kit.TextID = "relay.request.for.hint"
	textRequestForMe        kit.TextID = "relay.request.for.me"
	textRequestServiceHint  kit.TextID = "relay.request.service.hint"
	textRequestReasonField  kit.TextID = "relay.request.reason.field"
	textRequestReasonHint   kit.TextID = "relay.request.reason.hint"
	textRequestNoService    kit.TextID = "relay.request.noservice"
	textRequestOpenAlready  kit.TextID = "relay.request.openalready"
	textRequestTooMany      kit.TextID = "relay.request.toomany"
	textRequestWithdrawAsk  kit.TextID = "relay.request.withdraw.ask"
	textRequestDeclineAsk   kit.TextID = "relay.request.decline.ask"
	textRequestEndEffect    kit.TextID = "relay.request.end.effect"
	textRequestAnswerTitle  kit.TextID = "relay.request.answer.title"
	textRequestChoose       kit.TextID = "relay.request.choose"
	textRequestNewShare     kit.TextID = "relay.request.newshare"
	textRequestShareHint    kit.TextID = "relay.request.share.hint"
	textRequestNameHint     kit.TextID = "relay.request.name.hint"
	textRequestContinue     kit.TextID = "relay.request.continue"
	textRequestNoChoice     kit.TextID = "relay.request.nochoice"
	textRequestTargetTwice  kit.TextID = "relay.request.target.twice"
	textRequestTakenNext    kit.TextID = "relay.request.taken.next"
	textRequestAskedByName  kit.TextID = "relay.request.askedby.name"
	textRequestAskedBy      kit.TextID = "relay.request.askedby"
	textRequestAskedOf      kit.TextID = "relay.request.askedof"
	textRequestRightFor     kit.TextID = "relay.request.rightfor"
	textRequestOpens        kit.TextID = "relay.request.opens"
	textRequestOpensNew     kit.TextID = "relay.request.opens.new"
	textRequestMachine      kit.TextID = "relay.request.machine"
	textRequestThisMachine  kit.TextID = "relay.request.machine.this"
	textRequestWanted       kit.TextID = "relay.request.wanted"
	textRequestReason       kit.TextID = "relay.request.reason"
	textRequestExpiresAt    kit.TextID = "relay.request.expires.at"
	textRequestGrantAsk     kit.TextID = "relay.request.grant.ask"
	textRequestGrantEffect  kit.TextID = "relay.request.grant.effect"
	textRequestGiven        kit.TextID = "relay.request.given"
)

func englishRequests() map[kit.TextID]string {
	return map[kit.TextID]string{
		textPageClientRequests:  "Requests",
		textClientRequests:      "Ask others for access to a service, and answer who asks you.",
		textRequestsNone:        "You made and got no requests for access. Ask with {new}.",
		textRequestsFailed:      "The requests cannot be read: %s\nTry again with {reload}.",
		textRequestsUpdate:      "The server of this relay needs an update for requests for access. Ask the operator to update the server.",
		textRequestsUnconfirmed: "This machine asks and answers once another machine of yours has confirmed it.",
		textRequestDirection:    "Request",
		textRequestMade:         "you asked",
		textRequestReceived:     "asks you",
		textRequestFor:          "For",
		textRequestState:        "State",
		textRequestExpires:      "Expires",
		textRequestOpen:         "open",
		textRequestFulfilled:    "fulfilled",
		textRequestDeclined:     "declined",
		textRequestWithdrawn:    "withdrawn",
		textRequestExpired:      "expired",
		textRequestAsk:          "ask",
		textRequestShow:         "details",
		textRequestAnswer:       "answer",
		textRequestDecline:      "decline",
		textRequestWithdraw:     "withdraw",
		textRequestTitle:        "Request",
	}
}

func englishRequestAnswers() map[kit.TextID]string {
	return map[kit.TextID]string{
		textRequestAskTitle:    "Ask for access",
		textRequestAsked:       "The request is sent. It opens nothing until it is confirmed.",
		textRequestNobody:      "This machine sees nobody to ask.",
		textRequestPersonHint:  "Whose service you want to reach.",
		textRequestForHint:     "Who gets the right.",
		textRequestForMe:       "me",
		textRequestServiceHint: "What you want, such as ssh. The other side chooses what it opens.",
		textRequestReasonField: "Reason",
		textRequestReasonHint:  "Optional and short. The other side and the operator can read it.",
		textRequestNoService:   "Say which service you want.",
		textRequestOpenAlready: "You asked this already, and the request is still open.",
		textRequestTooMany:     "You made too many requests. Try again later.",
		textRequestWithdrawAsk: "Withdraw your request to %s for %s?",
		textRequestDeclineAsk:  "Decline the request of %s for %s?",
		textRequestEndEffect:   "The request ends without a right.",
		textRequestAnswerTitle: "Confirm a request",
		textRequestChoose:      "choose a service",
		textRequestNewShare:    "share a new one",
		textRequestShareHint:   "A service that this machine shares, or a new one with the name and target below.",
		textRequestNameHint:    "Only for a new share.",
		textRequestContinue:    "continue",
		textRequestNoChoice:    "Choose a service.",
		textRequestTargetTwice: "A target is only for a new share. Empty it or choose a new share.",
		textRequestTakenNext:   "Choose it above, or use another name.",
		textRequestAskedByName: "Asked by: %s",
		textRequestAskedBy:     "Asked by: %s, %s",
		textRequestAskedOf:     "Asked: %s, %s",
		textRequestRightFor:    "Right for: %s, %s",
		textRequestOpens:       "Service: %s at %s",
		textRequestOpensNew:    "Service: %s, shared now with the target %s",
		textRequestMachine:     "On this machine: %s",
		textRequestThisMachine: "On this machine.",
		textRequestWanted:      "Asked for: \"%s\"",
		textRequestReason:      "Reason: \"%s\"",
		textRequestExpiresAt:   "Expires: %s",
		textRequestGrantAsk:    "Let %s reach %s?",
		textRequestGrantEffect: "The right is for all machines of the person and holds at once.",
		textRequestGiven:       "The right is given and the request fulfilled.",
	}
}

func germanRequests() map[kit.TextID]string {
	return map[kit.TextID]string{
		textPageClientRequests:  "Anfragen",
		textClientRequests:      "Frage andere nach Zugriff auf einen Dienst und beantworte, wer dich fragt.",
		textRequestsNone:        "Du hast keine Anfrage um Zugriff gestellt oder erhalten. Stelle eine mit {new}.",
		textRequestsFailed:      "Die Anfragen lassen sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textRequestsUpdate:      "Der Server dieses Relays braucht für Anfragen um Zugriff ein Update. Bitte den Betreiber, den Server zu aktualisieren.",
		textRequestsUnconfirmed: "Dieser Rechner fragt und antwortet, sobald ein anderer deiner Rechner ihn bestätigt hat.",
		textRequestDirection:    "Anfrage",
		textRequestMade:         "gestellt an",
		textRequestReceived:     "fragt dich",
		textRequestFor:          "Für",
		textRequestState:        "Stand",
		textRequestExpires:      "Läuft ab",
		textRequestOpen:         "offen",
		textRequestFulfilled:    "erfüllt",
		textRequestDeclined:     "abgelehnt",
		textRequestWithdrawn:    "zurückgezogen",
		textRequestExpired:      "verfallen",
		textRequestAsk:          "Anfragen",
		textRequestShow:         "Details",
		textRequestAnswer:       "Beantworten",
		textRequestDecline:      "Ablehnen",
		textRequestWithdraw:     "Zurückziehen",
		textRequestTitle:        "Anfrage",
	}
}

func germanRequestAnswers() map[kit.TextID]string {
	return map[kit.TextID]string{
		textRequestAskTitle:    "Um Zugriff bitten",
		textRequestAsked:       "Die Anfrage ist gestellt. Sie öffnet nichts, solange sie nicht bestätigt ist.",
		textRequestNobody:      "Dieser Rechner sieht niemanden, den er fragen kann.",
		textRequestPersonHint:  "Wessen Dienst du erreichen willst.",
		textRequestForHint:     "Wer das Recht bekommt.",
		textRequestForMe:       "mich",
		textRequestServiceHint: "Was du willst, etwa ssh. Die andere Seite wählt, was sie öffnet.",
		textRequestReasonField: "Grund",
		textRequestReasonHint:  "Freiwillig und kurz. Die andere Seite und der Betreiber können ihn lesen.",
		textRequestNoService:   "Gib an, welchen Dienst du willst.",
		textRequestOpenAlready: "Das hast du schon angefragt, und die Anfrage ist noch offen.",
		textRequestTooMany:     "Du hast zu viele Anfragen gestellt. Versuche es später.",
		textRequestWithdrawAsk: "Deine Anfrage an %s nach %s zurückziehen?",
		textRequestDeclineAsk:  "Die Anfrage von %s nach %s ablehnen?",
		textRequestEndEffect:   "Die Anfrage endet ohne Recht.",
		textRequestAnswerTitle: "Anfrage bestätigen",
		textRequestChoose:      "Dienst wählen",
		textRequestNewShare:    "neu freigeben",
		textRequestShareHint:   "Eine Freigabe dieses Rechners oder eine neue mit Name und Ziel darunter.",
		textRequestNameHint:    "Nur für eine neue Freigabe.",
		textRequestContinue:    "Weiter",
		textRequestNoChoice:    "Wähle einen Dienst.",
		textRequestTargetTwice: "Ein Ziel gibt es nur für eine neue Freigabe. Leere es oder wähle eine neue.",
		textRequestTakenNext:   "Wähle sie oben oder nimm einen anderen Namen.",
		textRequestAskedByName: "Angefragt von: %s",
		textRequestAskedBy:     "Angefragt von: %s, %s",
		textRequestAskedOf:     "Gefragt: %s, %s",
		textRequestRightFor:    "Recht für: %s, %s",
		textRequestOpens:       "Dienst: %s auf %s",
		textRequestOpensNew:    "Dienst: %s, wird neu freigegeben mit dem Ziel %s",
		textRequestMachine:     "Auf diesem Rechner: %s",
		textRequestThisMachine: "Auf diesem Rechner.",
		textRequestWanted:      "Gewünscht: „%s“",
		textRequestReason:      "Grund: „%s“",
		textRequestExpiresAt:   "Läuft ab: %s",
		textRequestGrantAsk:    "%s den Dienst %s öffnen?",
		textRequestGrantEffect: "Das Recht gilt für alle Rechner der Person und sofort.",
		textRequestGiven:       "Das Recht ist vergeben und die Anfrage erfüllt.",
	}
}
