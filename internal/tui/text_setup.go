package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the setup of the server and how it is reached.
const (
	textKeyServer        kit.TextID = "relay.key.server"
	textKeyCaddy         kit.TextID = "relay.key.caddy"
	textKeyTraefik       kit.TextID = "relay.key.traefik"
	textSetupTitle       kit.TextID = "relay.setup.title"
	textSetupDomain      kit.TextID = "relay.setup.domain"
	textSetupNext        kit.TextID = "relay.setup.next"
	textSetupAsk         kit.TextID = "relay.setup.ask"
	textSetupConsequence kit.TextID = "relay.setup.consequence"
	textSetupNone        kit.TextID = "relay.setup.none"
	textSetupChoice      kit.TextID = "relay.setup.choice"
	textSetupInstall     kit.TextID = "relay.setup.install"
	textSetupInstalls    kit.TextID = "relay.setup.installs"
	textSetupNoUpdates   kit.TextID = "relay.setup.noupdates"
	textSetupCreates     kit.TextID = "relay.setup.creates"
	textSetupAppends     kit.TextID = "relay.setup.appends"
	textSetupReplaces    kit.TextID = "relay.setup.replaces"
	textSetupUnchanged   kit.TextID = "relay.setup.unchanged"
	textSetupWorking     kit.TextID = "relay.setup.working"
	textSetupApplying    kit.TextID = "relay.setup.applying"
	textSetupDone        kit.TextID = "relay.setup.done"
	textOperationNone    kit.TextID = "relay.operation.none"
	textOperationAddress kit.TextID = "relay.operation.address"
	textOperationProxy   kit.TextID = "relay.operation.proxy"
	textOperationListen  kit.TextID = "relay.operation.listen"
)

func englishSetup() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyServer:        "set up server",
		textKeyCaddy:         "install Caddy",
		textKeyTraefik:       "install Traefik",
		textSetupTitle:       "Server",
		textSetupNone:        "No reverse proxy serves port 443 of this machine. Install one?",
		textSetupChoice:      "It comes from its vendor, other services can use it as well, and it stays when the relay is removed. You see every change before it is made.",
		textSetupInstall:     "It relays the connections of all members. Port 443 goes to %s, which is installed for it:",
		textSetupInstalls:    "Installs %s from %s.",
		textSetupNoUpdates:   "It becomes /usr/local/bin/traefik and runs as the system user traefik. The system does not update it, so install new versions yourself.",
		textSetupDomain:      "Domain of the relay, such as relay.example.org. It has to lead to this machine.",
		textSetupNext:        "continue",
		textSetupAsk:         "Set up this machine as the server of the relay at %s?",
		textSetupConsequence: "It relays the connections of all members. Port 443 stays with %s, which gets a route:",
		textSetupCreates:     "New file %s:",
		textSetupAppends:     "Added at the end of %s:",
		textSetupReplaces:    "Replaced file %s:",
		textSetupUnchanged:   "The route exists already.",
		textSetupWorking:     "Looking for the reverse proxy of this machine ...",
		textSetupApplying:    "Setting up the server ...",
		textSetupDone:        "The server is set up. Clients reach it at %s.",
		textOperationNone:    "This server has no domain yet. Set it up with {set.server}.",
		textOperationAddress: "Clients reach this server at %s.",
		textOperationProxy:   "Reverse proxy on port 443: %s",
		textOperationListen:  "The relay itself listens only on %s.",
	}
}

func germanSetup() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyServer:        "Server einrichten",
		textKeyCaddy:         "Caddy installieren",
		textKeyTraefik:       "Traefik installieren",
		textSetupTitle:       "Server",
		textSetupNone:        "Port 443 dieses Rechners bedient kein Reverse Proxy. Einen installieren?",
		textSetupChoice:      "Er kommt von seinem Hersteller, auch andere Dienste können ihn nutzen, und er bleibt, wenn das Relay entfernt wird. Vorher siehst du jede Änderung.",
		textSetupInstall:     "Er vermittelt die Verbindungen aller Mitglieder. Port 443 geht an %s, der dafür installiert wird:",
		textSetupInstalls:    "Installiert %s von %s.",
		textSetupNoUpdates:   "Er wird zu /usr/local/bin/traefik und läuft als Systemnutzer traefik. Das System aktualisiert ihn nicht, neue Versionen installierst du selbst.",
		textSetupDomain:      "Domain des Relays, etwa relay.example.org. Sie muss zu diesem Rechner führen.",
		textSetupNext:        "weiter",
		textSetupAsk:         "Diesen Rechner als Server des Relays unter %s einrichten?",
		textSetupConsequence: "Er vermittelt die Verbindungen aller Mitglieder. Port 443 bleibt bei %s, dort entsteht eine Route:",
		textSetupCreates:     "Neue Datei %s:",
		textSetupAppends:     "Am Ende ergänzt in %s:",
		textSetupReplaces:    "Ersetzte Datei %s:",
		textSetupUnchanged:   "Die Route gibt es schon.",
		textSetupWorking:     "Sucht den Reverse Proxy dieses Rechners ...",
		textSetupApplying:    "Richtet den Server ein ...",
		textSetupDone:        "Der Server ist eingerichtet. Clients erreichen ihn unter %s.",
		textOperationNone:    "Dieser Server hat noch keine Domain. Richte ihn mit {set.server} ein.",
		textOperationAddress: "Clients erreichen diesen Server unter %s.",
		textOperationProxy:   "Reverse Proxy auf Port 443: %s",
		textOperationListen:  "Das Relay selbst hört nur auf %s.",
	}
}
