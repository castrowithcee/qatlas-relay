---
title: Lokale Benutzer eines Rechts
keywords: [Benutzer, lokal, zuordnen, Gruppe, Dienst]
---
Läuft der Client als Systemdienst, wählst du, welche Benutzer dieses Rechners sich mit einem Recht verbinden dürfen. Anfangs darf das niemand, außer wer den Client verwaltet.

# Die Benutzer

Gib die Namen der Benutzer durch Kommas getrennt ein. Die Liste ersetzt die bisherige: Wer darin fehlt, darf sich nicht mehr verbinden. Eine leere Liste lässt niemanden hinein.

„Speichern“ gilt sofort. „Abbrechen“ lässt die Liste, wie sie war.

# Die Gruppe

Jeder Benutzer braucht außerdem die Gruppe, die der Client hineinlässt. Für Benutzer, die noch nicht darin sind, zeigt qrelay einen Befehl. Den führt ein Administrator je Benutzer einmal aus, danach meldet sich der Benutzer neu an. Die Gruppe allein öffnet nichts.

Zu SSH steht mehr in der Shell unter „qrelay help ssh“.
