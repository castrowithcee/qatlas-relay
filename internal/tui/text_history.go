package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the history of past connections.
const (
	textHistoryLineOff       kit.TextID = "relay.history.line.off"
	textHistoryLineOn        kit.TextID = "relay.history.line.on"
	textHistoryLineOnDay     kit.TextID = "relay.history.line.on.day"
	textHistoryOff           kit.TextID = "relay.history.off"
	textHistoryLeft          kit.TextID = "relay.history.left"
	textHistoryOn            kit.TextID = "relay.history.on"
	textHistoryOnDay         kit.TextID = "relay.history.on.day"
	textHistoryProblem       kit.TextID = "relay.history.problem"
	textHistoryReading       kit.TextID = "relay.history.reading"
	textHistoryFailed        kit.TextID = "relay.history.failed"
	textHistoryFiltered      kit.TextID = "relay.history.filtered"
	textHistoryMore          kit.TextID = "relay.history.more"
	textHistoryList          kit.TextID = "relay.history.list"
	textHistoryNone          kit.TextID = "relay.history.none"
	textHistoryNoMatch       kit.TextID = "relay.history.nomatch"
	textHistoryStarted       kit.TextID = "relay.history.started"
	textHistoryEnded         kit.TextID = "relay.history.ended"
	textHistoryShow          kit.TextID = "relay.history.show"
	textHistoryBack          kit.TextID = "relay.history.back"
	textHistoryTurnOn        kit.TextID = "relay.history.turnon"
	textHistoryTurnOff       kit.TextID = "relay.history.turnoff"
	textHistoryKeep          kit.TextID = "relay.history.keep"
	textHistoryFilter        kit.TextID = "relay.history.filter"
	textHistoryDelete        kit.TextID = "relay.history.delete"
	textHistoryDeleted       kit.TextID = "relay.history.deleted"
	textHistoryOnTitle       kit.TextID = "relay.history.on.title"
	textHistoryOnAsk         kit.TextID = "relay.history.on.ask"
	textHistoryOnEffect      kit.TextID = "relay.history.on.effect"
	textHistoryDeleteAsk     kit.TextID = "relay.history.delete.ask"
	textHistoryDeleteEffect  kit.TextID = "relay.history.delete.effect"
	textHistoryShorten       kit.TextID = "relay.history.shorten"
	textHistoryShortenAsk    kit.TextID = "relay.history.shorten.ask"
	textHistoryShortenAskDay kit.TextID = "relay.history.shorten.ask.day"
	textHistoryShortenEffect kit.TextID = "relay.history.shorten.effect"
	textHistoryDays          kit.TextID = "relay.history.days"
	textHistoryDaysHint      kit.TextID = "relay.history.days.hint"
	textHistoryDaysBad       kit.TextID = "relay.history.days.bad"
	textHistoryPersonHint    kit.TextID = "relay.history.person.hint"
	textHistoryFrom          kit.TextID = "relay.history.from"
	textHistoryUntil         kit.TextID = "relay.history.until"
	textHistoryDateHint      kit.TextID = "relay.history.date.hint"
	textHistoryApply         kit.TextID = "relay.history.apply"
	textExplainHistory       kit.TextID = "relay.explain.history"
	textExplainHistorySwitch kit.TextID = "relay.explain.history.switch"
	textExplainHistoryKeep   kit.TextID = "relay.explain.history.keep"
	textMemberHistory        kit.TextID = "relay.connection.history"
	textMemberHistoryDay     kit.TextID = "relay.connection.history.day"
)

func englishHistory() map[kit.TextID]string {
	return map[kit.TextID]string{
		textHistoryLineOff:       "No history of past connections is kept.",
		textHistoryLineOn:        "A history of past connections is kept for %d days.",
		textHistoryLineOnDay:     "A history of past connections is kept for 1 day.",
		textHistoryOff:           "The history is off.",
		textHistoryLeft:          "Its entries stay until they expire.",
		textHistoryOn:            "The history is on and keeps each entry for %d days.",
		textHistoryOnDay:         "The history is on and keeps each entry for 1 day.",
		textHistoryProblem:       "The history is incomplete: %s",
		textHistoryReading:       "Reading the history ...",
		textHistoryFailed:        "The history cannot be read: %s\nTry again with {reload}.",
		textHistoryFiltered:      "Filter: %s",
		textHistoryMore:          "Only the newest %d entries show. Narrow the filter to see older ones.",
		textHistoryList:          "Past connections",
		textHistoryNone:          "No connection has ended yet.",
		textHistoryNoMatch:       "No entry matches the filter.",
		textHistoryStarted:       "Started",
		textHistoryEnded:         "Ended",
		textHistoryShow:          "history",
		textHistoryBack:          "back",
		textHistoryTurnOn:        "turn on",
		textHistoryTurnOff:       "turn off",
		textHistoryKeep:          "keep",
		textHistoryFilter:        "filter",
		textHistoryDelete:        "delete all",
		textHistoryDeleted:       "Entries deleted: %d.",
		textHistoryOnTitle:       "Switch the history on",
		textHistoryOnAsk:         "Keep a history of connections?",
		textHistoryOnEffect:      "All members of the relay see that it is kept and for how long. Older clients show that only after their update.",
		textHistoryDeleteAsk:     "Delete the whole history of connections?",
		textHistoryDeleteEffect:  "Every entry is deleted, also those the filter hides. This cannot be undone.",
		textHistoryShorten:       "shorten",
		textHistoryShortenAsk:    "Keep each entry for %d days only?",
		textHistoryShortenAskDay: "Keep each entry for 1 day only?",
		textHistoryShortenEffect: "Older entries are deleted now. This cannot be undone.",
		textHistoryDays:          "Days",
		textHistoryDaysHint:      "How long an entry is kept.",
		textHistoryDaysBad:       "Enter a number from 1 to %d.",
		textHistoryPersonHint:    "Name or security code, on either side. Empty for everyone.",
		textHistoryFrom:          "From day",
		textHistoryUntil:         "Until day",
		textHistoryDateHint:      "Like 2006-01-02. Empty for no bound.",
		textHistoryApply:         "apply",
		textExplainHistory:       "Shows past connections and whether they are recorded.",
		textExplainHistorySwitch: "Starts or stops recording past connections.",
		textExplainHistoryKeep:   "Sets how many days an entry stays.",
		textMemberHistory:        "The server keeps a history of connections, each entry for %d days.",
		textMemberHistoryDay:     "The server keeps a history of connections, each entry for 1 day.",
	}
}

func germanHistory() map[kit.TextID]string {
	return map[kit.TextID]string{
		textHistoryLineOff:       "Über vergangene Verbindungen wird kein Verlauf geführt.",
		textHistoryLineOn:        "Ein Verlauf vergangener Verbindungen wird %d Tage aufbewahrt.",
		textHistoryLineOnDay:     "Ein Verlauf vergangener Verbindungen wird 1 Tag aufbewahrt.",
		textHistoryOff:           "Der Verlauf ist aus.",
		textHistoryLeft:          "Seine Einträge bleiben, bis sie ablaufen.",
		textHistoryOn:            "Der Verlauf ist an und bewahrt jeden Eintrag %d Tage auf.",
		textHistoryOnDay:         "Der Verlauf ist an und bewahrt jeden Eintrag 1 Tag auf.",
		textHistoryProblem:       "Der Verlauf ist unvollständig: %s",
		textHistoryReading:       "Der Verlauf wird gelesen ...",
		textHistoryFailed:        "Der Verlauf lässt sich nicht lesen: %s\nVersuche es mit {reload} erneut.",
		textHistoryFiltered:      "Filter: %s",
		textHistoryMore:          "Nur die neuesten %d Einträge stehen hier. Ein engerer Filter zeigt ältere.",
		textHistoryList:          "Vergangene Verbindungen",
		textHistoryNone:          "Noch ist keine Verbindung beendet.",
		textHistoryNoMatch:       "Kein Eintrag passt zum Filter.",
		textHistoryStarted:       "Beginn",
		textHistoryEnded:         "Ende",
		textHistoryShow:          "Verlauf",
		textHistoryBack:          "zurück",
		textHistoryTurnOn:        "einschalten",
		textHistoryTurnOff:       "ausschalten",
		textHistoryKeep:          "Dauer",
		textHistoryFilter:        "filtern",
		textHistoryDelete:        "alles löschen",
		textHistoryDeleted:       "Gelöschte Einträge: %d.",
		textHistoryOnTitle:       "Verlauf einschalten",
		textHistoryOnAsk:         "Einen Verlauf der Verbindungen führen?",
		textHistoryOnEffect:      "Alle Mitglieder des Relays sehen, dass er geführt wird und wie lange. Ältere Clients zeigen das erst nach ihrem Update.",
		textHistoryDeleteAsk:     "Den ganzen Verlauf der Verbindungen löschen?",
		textHistoryDeleteEffect:  "Alle Einträge werden gelöscht, auch die vom Filter verborgenen. Das lässt sich nicht rückgängig machen.",
		textHistoryShorten:       "verkürzen",
		textHistoryShortenAsk:    "Jeden Eintrag nur noch %d Tage aufbewahren?",
		textHistoryShortenAskDay: "Jeden Eintrag nur noch 1 Tag aufbewahren?",
		textHistoryShortenEffect: "Ältere Einträge werden jetzt gelöscht. Das lässt sich nicht rückgängig machen.",
		textHistoryDays:          "Tage",
		textHistoryDaysHint:      "Wie lange ein Eintrag bleibt.",
		textHistoryDaysBad:       "Gib eine Zahl von 1 bis %d ein.",
		textHistoryPersonHint:    "Name oder Sicherheitscode, auf beiden Seiten. Leer für alle.",
		textHistoryFrom:          "Ab Tag",
		textHistoryUntil:         "Bis Tag",
		textHistoryDateHint:      "Wie 2006-01-02. Leer für keine Grenze.",
		textHistoryApply:         "anwenden",
		textExplainHistory:       "Zeigt vergangene Verbindungen und ob sie festgehalten werden.",
		textExplainHistorySwitch: "Beginnt oder beendet das Festhalten vergangener Verbindungen.",
		textExplainHistoryKeep:   "Legt fest, wie viele Tage ein Eintrag bleibt.",
		textMemberHistory:        "Der Server führt einen Verlauf der Verbindungen und bewahrt jeden Eintrag %d Tage auf.",
		textMemberHistoryDay:     "Der Server führt einen Verlauf der Verbindungen und bewahrt jeden Eintrag 1 Tag auf.",
	}
}
