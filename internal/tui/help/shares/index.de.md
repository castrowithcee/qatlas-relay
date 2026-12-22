---
title: Freigaben
keywords: [Freigabe, Dienst, Ziel, Port, SSH]
---
Eine Freigabe hat einen Namen, den andere sehen, und ein Ziel auf diesem Rechner, etwa den Namen ssh und das Ziel 127.0.0.1:22. Unter Linux und macOS kann das Ziel auch ein Unix-Socket sein. Das Ziel bleibt auf diesem Rechner. Ein neuer Rechner gibt nichts frei.

Eine Freigabe allein lässt noch niemanden hinein. Erreichen kann sie nur, wem du ein Recht gibst.

- Gib einen Dienst mit {new} frei.
- Markiere eine Freigabe mit {up} und {down} oder einem Klick und ändere ihr Ziel mit {enter} oder einem zweiten Klick.
- Beende die markierte Freigabe mit {delete}.
- Prüfe mit {test}, ob der markierte Dienst Verbindungen annimmt. Das Ergebnis steht mit Uhrzeit über der Liste.
- Lies die Liste mit {reload} neu ein.

Zu SSH steht mehr in der Shell unter „qrelay help ssh“.
