---
title: Den Server umziehen
keywords: [umziehen, Export, Import, Datei, Passwort, Sicherung]
---
Ein Server zieht in einer verschlüsselten Datei um, mit Schlüssel, Mitgliedern, Gruppen und Rechten. Die Mitglieder brauchen keine neue Einladung.

1. Exportiere den Server auf dem Rechner, auf dem er läuft.
2. Bringe die Datei auf den neuen Rechner und importiere sie dort.
3. Entferne den Server auf dem alten Rechner.
4. Lass die Domain zum neuen Rechner führen. Die Clients folgen von selbst.
5. Lösche die Datei.

# Die Felder

- **Aktion:** exportieren oder importieren. Exportieren kannst du nur einen Server, den du hier verwaltest.
- **Datei:** ein Pfad auf diesem Rechner. Ein Export legt eine neue Datei an.
- **Passwort:** verschlüsselt die Datei und öffnet sie wieder. Ein Export fragt zweimal danach. Wer Datei und Passwort hat, kann sich als dieser Server ausgeben. Bewahre beides getrennt auf.

# Die Antworten

- **weiter:** schreibt die Datei, oder öffnet sie und zeigt, was der Import ändern würde. Davor wirst du noch einmal gefragt. Ein Import ersetzt einen Server, den dieser Rechner hat.
- **Abbrechen:** ändert nichts.
