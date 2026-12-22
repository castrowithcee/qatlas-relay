package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// What each action does, in one sentence for the action overview and the command line.
const (
	textKeyPrevPage kit.TextID = "relay.key.page.previous"
	textKeyNextPage kit.TextID = "relay.key.page.next"

	textExplainLeft        kit.TextID = "relay.explain.left"
	textExplainRight       kit.TextID = "relay.explain.right"
	textExplainUp          kit.TextID = "relay.explain.up"
	textExplainDown        kit.TextID = "relay.explain.down"
	textExplainPageUp      kit.TextID = "relay.explain.page.up"
	textExplainPageDown    kit.TextID = "relay.explain.page.down"
	textExplainFirst       kit.TextID = "relay.explain.first"
	textExplainLast        kit.TextID = "relay.explain.last"
	textExplainEnter       kit.TextID = "relay.explain.enter"
	textExplainNext        kit.TextID = "relay.explain.next"
	textExplainPrevious    kit.TextID = "relay.explain.previous"
	textExplainToggle      kit.TextID = "relay.explain.toggle"
	textExplainOutline     kit.TextID = "relay.explain.outline"
	textExplainMenu        kit.TextID = "relay.explain.menu"
	textExplainServer      kit.TextID = "relay.explain.server"
	textExplainProxy       kit.TextID = "relay.explain.proxy"
	textExplainAuto        kit.TextID = "relay.explain.auto"
	textExplainCaddy       kit.TextID = "relay.explain.caddy"
	textExplainTraefik     kit.TextID = "relay.explain.traefik"
	textExplainDirect      kit.TextID = "relay.explain.direct"
	textExplainStart       kit.TextID = "relay.explain.start"
	textExplainStop        kit.TextID = "relay.explain.stop"
	textExplainBoot        kit.TextID = "relay.explain.boot"
	textExplainReject      kit.TextID = "relay.explain.reject"
	textExplainSwitch      kit.TextID = "relay.explain.switch"
	textExplainJoin        kit.TextID = "relay.explain.join"
	textExplainLeave       kit.TextID = "relay.explain.leave"
	textExplainCheck       kit.TextID = "relay.explain.check"
	textExplainConfirm     kit.TextID = "relay.explain.confirm"
	textExplainMove        kit.TextID = "relay.explain.move"
	textExplainOperator    kit.TextID = "relay.explain.operator"
	textExplainLimit       kit.TextID = "relay.explain.limit"
	textExplainLimitAll    kit.TextID = "relay.explain.limit.all"
	textExplainCopyWindows kit.TextID = "relay.explain.copywindows"
)

func englishExplain() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyPrevPage: "previous page",
		textKeyNextPage: "next page",

		textExplainLeft:        "Goes to the previous page, or to the previous value of a field.",
		textExplainRight:       "Goes to the next page, or to the next value of a field.",
		textExplainUp:          "Goes up one entry or one field.",
		textExplainDown:        "Goes down one entry or one field.",
		textExplainPageUp:      "Goes up by as many entries as fit the screen.",
		textExplainPageDown:    "Goes down by as many entries as fit the screen.",
		textExplainFirst:       "Goes to the first entry.",
		textExplainLast:        "Goes to the last entry.",
		textExplainEnter:       "Opens the marked entry or field, or confirms.",
		textExplainNext:        "Goes to the next field or button.",
		textExplainPrevious:    "Goes to the previous field or button.",
		textExplainToggle:      "Ticks the marked value or takes the tick away.",
		textExplainOutline:     "Shows all pages of the help as an overview.",
		textExplainMenu:        "Shows all pages, to open one of them.",
		textExplainServer:      "Sets up this machine as the server of a relay, or changes how it is reached.",
		textExplainProxy:       "Puts the relay behind the reverse proxy that runs on this machine.",
		textExplainAuto:        "Turns the automatic installation of newer releases on or off.",
		textExplainCaddy:       "Installs Caddy as the reverse proxy of the relay.",
		textExplainTraefik:     "Installs Traefik as the reverse proxy of the relay.",
		textExplainDirect:      "Lets the relay itself serve port 443, without a reverse proxy.",
		textExplainStart:       "Starts your client now and at every sign-in.",
		textExplainBoot:        "Starts your client whenever the machine boots, after asking.",
		textExplainStop:        "Stops your client, which then no longer starts by itself, after asking.",
		textExplainReject:      "Turns the new machine away, so it uses none of your rights.",
		textExplainSwitch:      "Lets the client run without anybody signed in, or only while you are signed in.",
		textExplainJoin:        "Makes this machine a client of a relay, with an invitation.",
		textExplainLeave:       "Takes this machine or all of yours out of the relay, after asking.",
		textExplainCheck:       "Compares the code of a new machine, to confirm or reject it.",
		textExplainConfirm:     "Answers the open question with yes.",
		textExplainMove:        "Exports the server to a file, or takes it over from one.",
		textExplainLimit:       "Limits how fast and how many connections the person of the marked machine may use.",
		textExplainLimitAll:    "Limits how fast and how many connections each member may use.",
		textExplainOperator:    "Names the person of the marked machine as the operator of the relay, or takes that back.",
		textExplainCopyWindows: "Copies the command for PowerShell.",
	}
}

func germanExplain() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyPrevPage: "Vorige Seite",
		textKeyNextPage: "Nächste Seite",

		textExplainLeft:        "Geht zur vorigen Seite oder zum vorigen Wert eines Felds.",
		textExplainRight:       "Geht zur nächsten Seite oder zum nächsten Wert eines Felds.",
		textExplainUp:          "Geht einen Eintrag oder ein Feld nach oben.",
		textExplainDown:        "Geht einen Eintrag oder ein Feld nach unten.",
		textExplainPageUp:      "Geht um so viele Einträge nach oben, wie auf den Bildschirm passen.",
		textExplainPageDown:    "Geht um so viele Einträge nach unten, wie auf den Bildschirm passen.",
		textExplainFirst:       "Geht zum ersten Eintrag.",
		textExplainLast:        "Geht zum letzten Eintrag.",
		textExplainEnter:       "Öffnet den markierten Eintrag oder das Feld oder bestätigt.",
		textExplainNext:        "Geht zum nächsten Feld oder zur nächsten Schaltfläche.",
		textExplainPrevious:    "Geht zum vorigen Feld oder zur vorigen Schaltfläche.",
		textExplainToggle:      "Hakt den markierten Wert an oder wieder ab.",
		textExplainOutline:     "Zeigt alle Seiten der Hilfe als Übersicht.",
		textExplainMenu:        "Zeigt alle Seiten, um eine davon zu öffnen.",
		textExplainServer:      "Richtet diesen Rechner als Server eines Relays ein oder ändert, wie er erreichbar ist.",
		textExplainProxy:       "Betreibt das Relay hinter dem Reverse Proxy, der auf diesem Rechner läuft.",
		textExplainAuto:        "Schaltet die automatische Installation neuer Versionen an oder aus.",
		textExplainCaddy:       "Installiert Caddy als Reverse Proxy des Relays.",
		textExplainTraefik:     "Installiert Traefik als Reverse Proxy des Relays.",
		textExplainDirect:      "Lässt das Relay selbst Port 443 bedienen, ohne Reverse Proxy.",
		textExplainStart:       "Startet deinen Client jetzt und bei jeder Anmeldung.",
		textExplainBoot:        "Startet deinen Client bei jedem Hochfahren, nach einer Rückfrage.",
		textExplainStop:        "Hält deinen Client an, der dann nicht mehr von selbst startet, nach einer Rückfrage.",
		textExplainReject:      "Weist den neuen Rechner ab, er nutzt dann keines deiner Rechte.",
		textExplainSwitch:      "Lässt den Client ohne Anmeldung laufen oder nur, während du angemeldet bist.",
		textExplainJoin:        "Macht diesen Rechner mit einer Einladung zum Client eines Relays.",
		textExplainLeave:       "Nimmt diesen Rechner oder alle deine aus dem Relay, nach einer Rückfrage.",
		textExplainCheck:       "Vergleicht den Code eines neuen Rechners, um ihn zu bestätigen oder abzulehnen.",
		textExplainConfirm:     "Beantwortet die offene Frage mit Ja.",
		textExplainMove:        "Exportiert den Server in eine Datei oder übernimmt ihn aus einer.",
		textExplainLimit:       "Begrenzt Tempo und Zahl der Verbindungen für die Person des markierten Rechners.",
		textExplainLimitAll:    "Begrenzt Tempo und Zahl der Verbindungen für jedes Mitglied.",
		textExplainOperator:    "Macht die Person des markierten Rechners zum Betreiber des Relays oder nimmt das zurück.",
		textExplainCopyWindows: "Kopiert den Befehl für PowerShell.",
	}
}
