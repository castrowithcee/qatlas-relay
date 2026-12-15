---
title: Einem Relay beitreten
keywords: [Beitritt, beitreten, Einladung, bestätigen, Code, Rechner]
---
# Beitreten

Der Betreiber eines Relays schickt dir eine Einladung: einen Befehl für das Terminal, der qrelay installiert und beitritt. Ist qrelay schon hier, tritt mit {relay.join} bei und füge den ganzen Befehl ein.

Dieser Rechner erzeugt einen eigenen Schlüssel, der ihn nie verlässt. Er gehört zu einem Relay.

# Wann der Client läuft

Der Client läuft für dich, ohne Adminrechte: Er startet, wenn du dich anmeldest, und endet, wenn du dich abmeldest. Andere Benutzer dieses Rechners haben eigene Clients. Starte ihn oder halte ihn an mit {set.client}. Schlüssel und Mitgliedschaft bleiben.

Ein Client als Systemdienst arbeitet auch, während niemand angemeldet ist. Wechsle zwischen beiden mit {set.mode}. Das braucht Adminrechte, der Rechner bleibt in seinem Relay derselbe.

# Ein weiterer Rechner von dir

Hast du schon andere Rechner im Relay, wartet der neue, bis du ihn auf einem davon bestätigst. Die Einladungen macht der Betreiber, deshalb kannst nur du deinen Rechner von einem fremden unterscheiden:

- Der neue Rechner zeigt seinen Code auf dieser Seite.
- Deine anderen Rechner zeigen die Anfrage auf derselben Seite. Öffne sie mit {machine.check}.
- Vergleiche beide Codes. Sind sie gleich, bestätige mit {machine.confirm}. Sind sie es nicht oder erwartest du keinen Rechner, lehne ihn mit {delete} ab.
