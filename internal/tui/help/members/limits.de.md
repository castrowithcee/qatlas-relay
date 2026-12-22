---
title: Ein Mitglied begrenzen
keywords: [Grenze, Tempo, Verbindungen, Bandbreite, Vorgabe]
---
Eine Grenze beschränkt, was ein Mitglied über den Server tut, auf allen seinen Rechnern zusammen. Ohne sie begrenzt das Relay nichts. Die Liste zeigt die geltende Grenze jeder Person, sobald es eine gibt, etwa 2.0 MiB/s, 3×: dieses Tempo und drei Verbindungen zur selben Zeit.

- **Grenze:** was für die Person des markierten Rechners abweicht.
- **Grenze für alle:** die Vorgabe für jedes Mitglied ohne eigene.

# Die beiden Grenzen

- **Tempo:** wie viel je Sekunde, in beide Richtungen. Ein neues Tempo gilt auch für laufende Verbindungen.
- **Verbindungen:** wie viele Verbindungen zu Diensten zur selben Zeit. Eine kleinere Zahl beendet keine davon, sie lehnt nur neue ab.

Eine Verbindung zählt für die Person, die sie öffnet. Jede Grenze ist **ein Wert**, den du schreibst, **ohne Grenze**, oder für ein einzelnes Mitglied **Vorgabe**, die dem folgt, was für alle gilt.

# Was eine Grenze nicht erfasst

Direkte Verbindungen zwischen zwei Rechnern laufen nicht über den Server, deshalb gilt für sie keine Grenze.

„Speichern“ setzt die Grenzen, „Abbrechen“ ändert nichts.
