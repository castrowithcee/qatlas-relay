package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the header, each state with a shorter form for a narrow terminal.
const (
	textHeaderRemoved       kit.TextID = "relay.header.removed"
	textHeaderRemovedShort  kit.TextID = "relay.header.removed.short"
	textHeaderOffline       kit.TextID = "relay.header.offline"
	textHeaderOfflineShort  kit.TextID = "relay.header.offline.short"
	textHeaderMachine       kit.TextID = "relay.header.machine"
	textHeaderMachineShort  kit.TextID = "relay.header.machine.short"
	textHeaderRequests      kit.TextID = "relay.header.requests"
	textHeaderRequestsShort kit.TextID = "relay.header.requests.short"
	textHeaderServer        kit.TextID = "relay.header.server"
	textHeaderServerShort   kit.TextID = "relay.header.server.short"
	textHeaderRestart       kit.TextID = "relay.header.restart"
	textHeaderRestartShort  kit.TextID = "relay.header.restart.short"
	textHeaderNewer         kit.TextID = "relay.header.newer"
	textHeaderNewerShort    kit.TextID = "relay.header.newer.short"
)

func englishHeader() map[kit.TextID]string {
	return map[kit.TextID]string{
		textHeaderRemoved:       "removed from the relay",
		textHeaderRemovedShort:  "removed",
		textHeaderOffline:       "client not connected",
		textHeaderOfflineShort:  "offline",
		textHeaderMachine:       "new machine waits",
		textHeaderMachineShort:  "new machine",
		textHeaderRequests:      "access request waits",
		textHeaderRequestsShort: "request",
		textHeaderServer:        "server does not run",
		textHeaderServerShort:   "server off",
		textHeaderRestart:       "restart qrelay",
		textHeaderRestartShort:  "restart",
		textHeaderNewer:         "%s available",
		textHeaderNewerShort:    "new: %s",
	}
}

func germanHeader() map[kit.TextID]string {
	return map[kit.TextID]string{
		textHeaderRemoved:       "aus dem Relay entfernt",
		textHeaderRemovedShort:  "entfernt",
		textHeaderOffline:       "Client nicht verbunden",
		textHeaderOfflineShort:  "getrennt",
		textHeaderMachine:       "neuer Rechner wartet",
		textHeaderMachineShort:  "neuer Rechner",
		textHeaderRequests:      "Anfrage wartet",
		textHeaderRequestsShort: "Anfrage",
		textHeaderServer:        "Server läuft nicht",
		textHeaderServerShort:   "Server aus",
		textHeaderRestart:       "qrelay neu starten",
		textHeaderRestartShort:  "neu starten",
		textHeaderNewer:         "%s verfügbar",
		textHeaderNewerShort:    "neu: %s",
	}
}
