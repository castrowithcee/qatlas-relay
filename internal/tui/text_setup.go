package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the setup of the server and how it is reached.
const (
	textKeyServer          kit.TextID = "relay.key.server"
	textKeyCaddy           kit.TextID = "relay.key.caddy"
	textKeyTraefik         kit.TextID = "relay.key.traefik"
	textKeyProxy           kit.TextID = "relay.key.proxy"
	textKeyDirect          kit.TextID = "relay.key.direct"
	textSetupSwitch        kit.TextID = "relay.setup.switch"
	textSetupKeep          kit.TextID = "relay.setup.keep"
	textSetupStops         kit.TextID = "relay.setup.stops"
	textSetupStarts        kit.TextID = "relay.setup.starts"
	textSetupDirect        kit.TextID = "relay.setup.direct"
	textSetupTerms         kit.TextID = "relay.setup.terms"
	textOperationDirect    kit.TextID = "relay.operation.direct"
	textSetupTitle         kit.TextID = "relay.setup.title"
	textSetupDomain        kit.TextID = "relay.setup.domain"
	textSetupNext          kit.TextID = "relay.setup.next"
	textSetupAsk           kit.TextID = "relay.setup.ask"
	textSetupConsequence   kit.TextID = "relay.setup.consequence"
	textSetupNone          kit.TextID = "relay.setup.none"
	textSetupChoice        kit.TextID = "relay.setup.choice"
	textSetupInstall       kit.TextID = "relay.setup.install"
	textSetupInstalls      kit.TextID = "relay.setup.installs"
	textSetupNoUpdates     kit.TextID = "relay.setup.noupdates"
	textSetupCreates       kit.TextID = "relay.setup.creates"
	textSetupAppends       kit.TextID = "relay.setup.appends"
	textSetupReplaces      kit.TextID = "relay.setup.replaces"
	textSetupUnchanged     kit.TextID = "relay.setup.unchanged"
	textSetupAllows        kit.TextID = "relay.setup.allows"
	textSetupPackageAllows kit.TextID = "relay.setup.package.allows"
	textSetupRevokes       kit.TextID = "relay.setup.revokes"
	textSetupWorking       kit.TextID = "relay.setup.working"
	textSetupApplying      kit.TextID = "relay.setup.applying"
	textSetupDone          kit.TextID = "relay.setup.done"
	textOperationNone      kit.TextID = "relay.operation.none"
	textOperationAddress   kit.TextID = "relay.operation.address"
	textOperationProxy     kit.TextID = "relay.operation.proxy"
	textOperationListen    kit.TextID = "relay.operation.listen"
)

func englishSetup() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyServer:          "set up server",
		textKeyCaddy:           "install Caddy",
		textKeyTraefik:         "install Traefik",
		textKeyProxy:           "use the reverse proxy",
		textKeyDirect:          "port 443 for the relay",
		textSetupSwitch:        "Who serves port 443 of this machine?",
		textSetupKeep:          "Clients notice only a short interruption. A proxy that loses the port is stopped and keeps its route. You see every change before it is made.",
		textSetupStops:         "Stops %s. Every other site behind it goes offline.",
		textSetupStarts:        "Starts %s again, with the route that it still has.",
		textSetupDirect:        "It relays the connections of all members and takes port 443 itself. No other service can use the port.",
		textSetupTerms:         "The certificate for the domain comes from Let's Encrypt, whose terms of service apply.",
		textOperationDirect:    "The relay has port 443 to itself and gets its certificate from Let's Encrypt.",
		textSetupTitle:         "Server",
		textSetupNone:          "No reverse proxy serves port 443 of this machine. Install one?",
		textSetupChoice:        "It comes from its vendor, other services can use it as well, and it stays when the relay is removed. Give port 443 to the relay only where nothing else needs it. You see every change before it is made.",
		textSetupInstall:       "It relays the connections of all members. Port 443 goes to %s, which is installed for it:",
		textSetupInstalls:      "Installs %s from %s.",
		textSetupNoUpdates:     "It becomes /usr/local/bin/traefik and runs as the system user traefik. The system does not update it, so install new versions yourself.",
		textSetupDomain:        "Domain of the relay, such as relay.example.org. It has to lead to this machine.",
		textSetupNext:          "continue",
		textSetupAsk:           "Set up this machine as the server of the relay at %s?",
		textSetupConsequence:   "It relays the connections of all members. Port 443 stays with %s, which gets a route:",
		textSetupCreates:       "New file %s:",
		textSetupAppends:       "Added at the end of %s:",
		textSetupReplaces:      "Replaced file %s:",
		textSetupUnchanged:     "The route exists already.",
		textSetupAllows:        "SELinux on RHEL keeps %s from reaching the relay. Allows it for good, for every web server: %s",
		textSetupPackageAllows: "SELinux is enforcing. The package lets every web server connect, for good, also after the relay is removed: %s",
		textSetupRevokes:       "Turns off the SELinux switch that qrelay turned on: %s",
		textSetupWorking:       "Looking for the reverse proxy of this machine ...",
		textSetupApplying:      "Setting up the server ...",
		textSetupDone:          "The server is set up. Clients reach it at %s.",
		textOperationNone:      "This server has no domain yet. Set it up with {set.server}.",
		textOperationAddress:   "Clients reach this server at %s.",
		textOperationProxy:     "Reverse proxy on port 443: %s",
		textOperationListen:    "The relay itself listens only on %s.",
	}
}

func germanSetup() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyServer:          "Server einrichten",
		textKeyCaddy:           "Caddy installieren",
		textKeyTraefik:         "Traefik installieren",
		textKeyProxy:           "Reverse Proxy nutzen",
		textKeyDirect:          "Port 443 für das Relay",
		textSetupSwitch:        "Wer bedient Port 443 dieses Rechners?",
		textSetupKeep:          "Clients merken nur eine kurze Unterbrechung. Ein Proxy, der den Port verliert, wird beendet und behält seine Route. Vorher siehst du jede Änderung.",
		textSetupStops:         "Beendet %s. Jede andere Seite dahinter ist dann offline.",
		textSetupStarts:        "Startet %s wieder, mit der Route, die er noch hat.",
		textSetupDirect:        "Er vermittelt die Verbindungen aller Mitglieder und belegt Port 443 selbst. Kein anderer Dienst kann den Port nutzen.",
		textSetupTerms:         "Das Zertifikat für die Domain kommt von Let's Encrypt, dessen Nutzungsbedingungen gelten.",
		textOperationDirect:    "Das Relay hat Port 443 für sich und holt sein Zertifikat von Let's Encrypt.",
		textSetupTitle:         "Server",
		textSetupNone:          "Port 443 dieses Rechners bedient kein Reverse Proxy. Einen installieren?",
		textSetupChoice:        "Er kommt von seinem Hersteller, auch andere Dienste können ihn nutzen, und er bleibt, wenn das Relay entfernt wird. Gib dem Relay Port 443 nur, wenn ihn sonst nichts braucht. Vorher siehst du jede Änderung.",
		textSetupInstall:       "Er vermittelt die Verbindungen aller Mitglieder. Port 443 geht an %s, der dafür installiert wird:",
		textSetupInstalls:      "Installiert %s von %s.",
		textSetupNoUpdates:     "Er wird zu /usr/local/bin/traefik und läuft als Systemnutzer traefik. Das System aktualisiert ihn nicht, neue Versionen installierst du selbst.",
		textSetupDomain:        "Domain des Relays, etwa relay.example.org. Sie muss zu diesem Rechner führen.",
		textSetupNext:          "weiter",
		textSetupAsk:           "Diesen Rechner als Server des Relays unter %s einrichten?",
		textSetupConsequence:   "Er vermittelt die Verbindungen aller Mitglieder. Port 443 bleibt bei %s, dort entsteht eine Route:",
		textSetupCreates:       "Neue Datei %s:",
		textSetupAppends:       "Am Ende ergänzt in %s:",
		textSetupReplaces:      "Ersetzte Datei %s:",
		textSetupUnchanged:     "Die Route gibt es schon.",
		textSetupAllows:        "SELinux unter RHEL verbietet %s die Verbindung zum Relay. Erlaubt sie dauerhaft, für jeden Webserver: %s",
		textSetupPackageAllows: "SELinux steht auf enforcing. Das Paket erlaubt jedem Webserver Verbindungen, dauerhaft, auch nach dem Entfernen des Relays: %s",
		textSetupRevokes:       "Schaltet den SELinux-Schalter wieder aus, den qrelay eingeschaltet hat: %s",
		textSetupWorking:       "Sucht den Reverse Proxy dieses Rechners ...",
		textSetupApplying:      "Richtet den Server ein ...",
		textSetupDone:          "Der Server ist eingerichtet. Clients erreichen ihn unter %s.",
		textOperationNone:      "Dieser Server hat noch keine Domain. Richte ihn mit {set.server} ein.",
		textOperationAddress:   "Clients erreichen diesen Server unter %s.",
		textOperationProxy:     "Reverse Proxy auf Port 443: %s",
		textOperationListen:    "Das Relay selbst hört nur auf %s.",
	}
}
