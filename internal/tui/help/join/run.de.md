---
title: Wann der Client läuft
keywords: [starten, anhalten, Anmeldung, Hochfahren, Linger, Dienst, Adminrechte]
---
# Starten und Anhalten

Dein Client braucht keine Adminrechte. Einmal mit {start} gestartet, läuft er jetzt und bei jeder Anmeldung und endet, wenn du dich abmeldest. Andere Benutzer dieses Rechners haben eigene Clients.

Die Frage nach dem Anhalten hat zwei Antworten:

- **Anhalten:** Der Client endet und startet bei der Anmeldung nicht mehr. Dieser Rechner ist nicht verbunden, bis du ihn wieder startest. Schlüssel und Mitgliedschaft bleiben.
- **Abbrechen:** Der Client läuft weiter.

# Ab dem Hochfahren starten

Unter Linux kann dein Client auch beim Hochfahren starten und nach dem Abmelden weiterlaufen: {client.boot}, auch für einen Client, der schon läuft. Das schaltet Linger für deinen Benutzer ein. Es gilt für alle deine Dienste, deshalb wirst du vorher gefragt.

- **Einschalten:** schaltet Linger ein. Überlässt das System das einem Administrator, startet der Client weiter bei der Anmeldung und du siehst den Befehl dafür.
- **Abbrechen:** lässt alles, wie es ist.

Linger bleibt eingeschaltet, wenn der Client angehalten oder entfernt wird, weil andere deiner Dienste es brauchen können. Du siehst den Befehl zum Ausschalten. Ist dein Home verschlüsselt und wird erst mit der Anmeldung geöffnet, kann der Client vorher nicht starten. macOS und Windows haben diese Möglichkeit nicht, dort ist ein Systemdienst der Weg.

# Ohne oder mit Anmeldung

Ein Client kann auch ein Systemdienst sein. Dann startet er mit dem Rechner und arbeitet, während niemand angemeldet ist.

- **Wechseln:** wechselt zur anderen Betriebsart. Das braucht Adminrechte, deshalb fragt das System nach einem Passwort oder einer Erlaubnis. Der Rechner bleibt in seinem Relay derselbe.
- **Abbrechen:** lässt alles, wie es ist.
