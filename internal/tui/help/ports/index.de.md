---
title: Ports
keywords: [Port, Weiterleitung, Adresse, localhost, Benutzer, abgewiesen]
---
Ein Port führt ein Programm dieses Rechners zu einem Dienst eines anderen Rechners, an dem du ein Recht hast. Das Programm verbindet sich mit der Adresse in der Liste, etwa 127.0.0.1:8080.

Jeder Benutzer dieses Rechners erreicht die Adresse, deshalb prüft der Client bei jeder Verbindung, welchem Benutzer sie gehört. Ein Client, der für dich läuft, lässt nur dich hinein. Ein Client, der als Systemdienst läuft, lässt den hinein, der den Port geöffnet hat und den Client verwaltet, und die Benutzer, denen das Recht zugeordnet ist. Eine Verbindung ohne sicheren Benutzer wird abgewiesen.

- Öffne einen Port mit {new}.
- Markiere einen Port mit {up} und {down}. Über der Liste siehst du, warum er nicht offen ist und welche Verbindung er zuletzt abgewiesen hat.
- Schließe den markierten Port mit {delete}.
- Prüfe mit {test}, ob der Dienst hinter dem markierten Port Verbindungen annimmt. Das Ergebnis steht mit Uhrzeit über der Liste.
- Lies die Liste mit {reload} neu ein.

Ein Port bleibt, bis du ihn schließt, und öffnet sich wieder, wenn der Client startet. Unter Windows öffnet ein Client, der als Systemdienst läuft, keine Ports.

SSH braucht keinen Port. Mehr dazu steht in der Shell unter „qrelay help ssh“.
