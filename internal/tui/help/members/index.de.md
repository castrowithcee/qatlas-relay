---
title: Mitglieder und Einladungen
keywords: [Mitglied, Person, Rechner, Einladung, einladen, Code, entfernen]
---
# Mitglieder

Ein Mitglied ist eine Person mit allen ihren Rechnern. Jeder Rechner hat einen Code, die Person ebenso. Menschen vergleichen einen Code auf einem anderen Weg, etwa am Telefon, um sicher zu wissen, mit wem sie es zu tun haben.

Ein wartender Rechner ist mit einer Einladung für einen weiteren Rechner beigetreten, und seine Person hat ihn noch nicht bestätigt. Bis dahin nutzt er keines ihrer Rechte.

# Entfernen

Markiere einen Rechner und öffne die Frage mit {delete}. {machine.confirm} entfernt den Rechner, {delete} die Person mit allen Rechnern. Offene Verbindungen enden sofort, vergebene und erhaltene Rechte verfallen, und der Schlüssel kommt nie wieder hinein. Ohne den letzten bestätigten Rechner geht auch die Person. Hinein kommen sie nur mit einer neuen Einladung.

# Rechte zwischen Mitgliedern

Öffne mit {enter} die Rechte aller Mitglieder und gehe mit {back} zurück. Ein Recht auf einen Dienst vergibt nur der Besitzer des Rechners. Du kannst das markierte mit {delete} entziehen. Offene Verbindungen laufen weiter.

# Einladungen

- Lade mit {new} eine neue Person ein oder einen weiteren Rechner eines Mitglieds.
- Schicke der Person den Befehl für ihr System. Kopiere ihn mit {copy} für Linux, macOS und WSL, mit {copy.windows} für Windows. Er installiert qrelay, wo es fehlt, und tritt bei.
- Der Befehl steht nur einmal da, gilt einmal und läuft nach einem Tag ab. Hinein kommt, wer ihn zuerst ausführt. Schicke ihn deshalb auf einem Weg, den nur die Person liest.
- Ziehe die markierte Einladung mit {delete} zurück.
- Lies die Liste mit {reload} neu ein.

Wer das darf, hängt am Server: root und die Mitglieder seiner Gruppe verwalten ihn.
