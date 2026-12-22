---
title: Einen Dienst freigeben
keywords: [Freigabe, Name, Ziel, Adresse, Port, beenden]
---
# Die Felder

- **Name:** So sehen ihn andere, etwa ssh oder web-2. Er bleibt, weil sich Rechte auf ihn beziehen.
- **Ziel:** wo der Dienst auf diesem Rechner hört: ein Port wie 22 oder eine seiner Adressen mit Port, etwa 127.0.0.1:22. Die Adresse eines anderen Rechners wird abgelehnt.

„Speichern“ gibt den Dienst sofort frei oder ändert sein Ziel für neue Verbindungen. Ohne Recht kommt niemand hinein. „Abbrechen“ ändert nichts. Zum nächsten Feld gehst du mit {tab.next}.

# Unix-Sockets

Unter Linux und macOS kann das Ziel der absolute Pfad eines Unix-Sockets sein. Der laufende Client muss ihn öffnen können, läuft also unter dem Benutzer des Dienstes. Unter Linux sieht der Systemdienst keine Home-Verzeichnisse, kein /tmp und kein /run/user. Der Client merkt sich den Besitzer des Sockets und verbindet nur, solange er noch ihm gehört und dort dieser Benutzer oder root antwortet. „Speichern“ merkt sich den Besitzer neu.

Ein Socket, der praktisch root gibt, etwa der von Docker, wird erst nach „Trotzdem freigeben“ freigegeben. Ein Unix-Socket kennt kein Zurücksetzen: Bricht eine Verbindung ab, sieht der Dienst ein gewöhnliches Ende der Daten.

# Beenden

- **Freigabe beenden:** Niemand kann sich mehr mit dem Dienst verbinden. Offene Verbindungen laufen weiter.
- **Abbrechen:** Der Dienst bleibt freigegeben.

Zu SSH steht mehr in der Shell unter „qrelay help ssh“.
