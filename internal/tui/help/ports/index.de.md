---
title: Ports
keywords: [Port, Weiterleitung, Adresse, localhost, Benutzer, abgewiesen]
---
# Ports

Ein Port führt ein Programm dieses Rechners zu einem Dienst eines anderen Rechners, an dem du ein Recht hast. Das Programm verbindet sich mit der Adresse in der Liste, etwa 127.0.0.1:8080. SSH braucht keinen Port.

Jeder Benutzer dieses Rechners erreicht die Adresse, deshalb prüft der Client bei jeder Verbindung, welchem Benutzer sie gehört. Ein Client, der für dich läuft, lässt nur dich hinein. Ein Client, der als Systemdienst läuft, lässt den hinein, der den Port geöffnet hat und den Client verwaltet, und die Benutzer, denen das Recht zugeordnet ist. Eine Verbindung ohne sicheren Benutzer wird abgewiesen.

- Öffne einen Port mit {new}. Wähle den Dienst und, wenn ein Programm einen bestimmten braucht, die Nummer des Ports.
- Markiere einen Port mit {up} und {down}. Über der Liste siehst du, warum er nicht offen ist und welche Verbindung er zuletzt abgewiesen hat.
- Schließe den markierten Port mit {delete}. Seine Verbindungen enden.
- Lies die Liste mit {reload} erneut.

Ein Port bleibt, bis du ihn schließt, und öffnet sich wieder, wenn der Client startet. Unter Windows öffnet ein Client, der als Systemdienst läuft, keine Ports.

Im Formular gehst du mit {tab.next} zum nächsten Feld, speicherst mit {save} und schließt es mit {back} ohne Änderung.
