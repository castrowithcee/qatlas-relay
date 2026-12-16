---
title: Einem Relay beitreten
keywords: [Beitritt, beitreten, Einladung, bestätigen, Code, Rechner, verlassen]
---
# Beitreten

Der Betreiber eines Relays schickt dir eine Einladung: einen Befehl für das Terminal, der qrelay installiert und beitritt. Ist qrelay schon hier, tritt mit {relay.join} bei und füge den ganzen Befehl ein.

Dieser Rechner erzeugt einen eigenen Schlüssel, der ihn nie verlässt. Er gehört zu einem Relay.

# Wann der Client läuft

Der Client läuft für dich, ohne Adminrechte: Er startet, wenn du dich anmeldest, und endet, wenn du dich abmeldest. Andere Benutzer dieses Rechners haben eigene Clients. Starte ihn mit {start} und halte ihn mit {stop} an. Schlüssel und Mitgliedschaft bleiben.

Ein Client als Systemdienst arbeitet auch, während niemand angemeldet ist. Wechsle zwischen beiden mit {set.mode}. Das braucht Adminrechte, der Rechner bleibt in seinem Relay derselbe.

# Ein weiterer Rechner von dir

Hast du schon andere Rechner im Relay, wartet der neue, bis du ihn auf einem davon bestätigst. Die Einladungen macht der Betreiber, deshalb kannst nur du deinen Rechner von einem fremden unterscheiden:

- Der neue Rechner zeigt seinen Code auf dieser Seite.
- Deine anderen Rechner zeigen die Anfrage auf derselben Seite. Öffne sie mit {machine.check}.
- Vergleiche beide Codes. Sind sie gleich, bestätige mit {machine.confirm}. Sind sie es nicht oder erwartest du keinen Rechner, lehne ihn mit {reject} ab.

# Das Relay verlassen

Verlasse das Relay mit {relay.leave}, mit diesem Rechner oder mit allen deinen. Offene Verbindungen enden, vergebene und erhaltene Rechte verfallen, und der Client wird mit seinem Schlüssel und der Liste seiner Freigaben von diesem Rechner entfernt. Bleibt kein anderer bestätigter Rechner von dir, verlässt du das Relay als Person. Zurück kommst du nur mit einer neuen Einladung.

Ein Client als Systemdienst bleibt ohne Relay zurück, bis ein Administrator ihn mit „qrelay service remove client --mode system“ entfernt.
