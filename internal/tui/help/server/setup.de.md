---
title: Den Server einrichten
keywords: [einrichten, Domain, Reverse Proxy, Caddy, Traefik, Port 443, Zertifikat]
---
Bis zu drei Fragen führen zum Server. {back} beendet die Einrichtung bei jeder davon, und nichts ist geändert.

# Die Domain

Unter diesem Namen erreichen Clients den Server. Er muss deshalb schon zu diesem Rechner führen.

# RHEL 9 und 10

Verbietet SELinux dem Reverse Proxy die Verbindung zum Relay, schaltet der Plan einen SELinux-Schalter ein. Er geht wieder aus, wenn der Server entfernt wird oder Port 443 übernimmt, sofern die Einrichtung ihn eingeschaltet hat. Sperrt firewalld Port 80 oder 443, erfährst du, wie du ihn öffnest. Die Firewall bleibt, wie sie ist.

# Wer Port 443 bedient

Das wirst du gefragt, wenn hier kein Reverse Proxy läuft oder wenn du einen eingerichteten Server änderst.

- **Reverse Proxy nutzen:** Der Proxy, der hier läuft, behält den Port und bekommt eine Route zum Relay.
- **Caddy installieren**, **Traefik installieren:** installiert den Proxy von seinem Hersteller, unter Debian, Ubuntu sowie RHEL 9 und 10 mit verwandten Systemen. Unter RHEL mit SELinux im Modus enforcing schaltet das Paket von Caddy den Schalter dauerhaft ein. Auch andere Dienste können ihn nutzen, und er bleibt, wenn das Relay entfernt wird. Traefik aktualisiert das System nicht, das machst du.
- **Port 443 für das Relay:** Das Relay belegt den Port selbst und holt sein Zertifikat von Let's Encrypt. Kein anderer Dienst kann den Port dann nutzen.

Ein Proxy, der den Port verliert, wird beendet. Jede andere Seite dahinter ist dann offline.

# Der Plan

Du siehst jede Datei und jeden Dienst, die sich ändern würden. Blättere mit {page.up} und {page.down}.

- **Server einrichten:** nimmt die Änderungen vor und startet den Server. Läuft schon einer, merken Clients eine kurze Unterbrechung.
- **Abbrechen:** lässt den Rechner, wie er ist.
