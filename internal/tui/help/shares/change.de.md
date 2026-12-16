---
title: Einen Dienst freigeben
keywords: [Freigabe, Name, Ziel, Adresse, Port, beenden]
---
# Die Felder

- **Name:** So sehen ihn andere, etwa ssh oder web-2. Er bleibt, weil sich Rechte auf ihn beziehen.
- **Ziel:** wo der Dienst auf diesem Rechner hört: ein Port wie 22 oder eine seiner Adressen mit Port, etwa 127.0.0.1:22. Die Adresse eines anderen Rechners wird abgelehnt.

„Speichern“ gibt den Dienst sofort frei oder ändert sein Ziel für neue Verbindungen. Ohne Recht kommt niemand hinein. „Abbrechen“ ändert nichts. Zum nächsten Feld gehst du mit {tab.next}.

# Beenden

- **Freigabe beenden:** Niemand kann sich mehr mit dem Dienst verbinden. Offene Verbindungen laufen weiter.
- **Abbrechen:** Der Dienst bleibt freigegeben.

Zu SSH steht mehr in der Shell unter „qrelay help ssh“.
