---
title: Rechte
keywords: [Recht, Zugriff, Kontakt, Code, vergleichen, entziehen]
---
# Rechte

Mit einem Recht erreicht eine Person einen Dienst eines Rechners, und nur in diese Richtung. Es wird auf dem Rechner vergeben, der den Dienst freigibt, und gilt sofort. Der Betreiber des Relays sieht jedes Recht und kann es entziehen, aber keines vergeben.

- Gib mit {new} ein Recht. Wähle den Dienst und füge den Kontakttext der Person ein. Wen du schon siehst, kannst du stattdessen auswählen oder mit Namen nennen: den Betreiber, alle, mit denen dich ein Recht verbindet, und die Personen einer Gruppe, in der ihr einander seht.
- Wähle eine Gruppe, um jeder Person darin auf einmal ein eigenes Recht zu geben. Du siehst die Personen, bevor du zustimmst. Wer später in die Gruppe kommt, hat kein Recht.
- Öffne mit {enter} den Sicherheitscode zum markierten Recht.
- Entziehe das markierte Recht mit {delete}. Offene Verbindungen laufen weiter.
- Lies die Liste mit {reload} neu ein.

# Kontakttext

Um ein Recht zu bekommen, öffne mit {copy} deinen eigenen Kontakttext und schicke ihn dem Besitzer des Rechners. Er sagt nur, wer du bist. Er ist kein Geheimnis und öffnet nichts. In der Shell zeigt ihn "qrelay contact".

# Ein Recht nutzen

Programme erreichen den Dienst über "qrelay connect DIENST PERSON RECHNER" in der Shell. "qrelay help ssh" zeigt den Eintrag für die Konfiguration von SSH.

Läuft der Client als Dienst des Systems, wählst du mit {edit}, welche Benutzer dieses Rechners sich mit dem markierten Recht verbinden dürfen. Anfangs darf das niemand, außer wer den Client verwaltet. Jeder Benutzer braucht außerdem die Gruppe, die das Programm nennt.

# Den Code vergleichen

Namen kommen vom Server, und nur am Sicherheitscode erkennst du, dass sich niemand für jemand anderen ausgibt. Vergleiche ihn auf einem anderen Weg, etwa am Telefon: Der Code in der Liste muss der sein, den die andere Person bei ihrem eigenen Kontakttext sieht. Halte das dann mit {machine.confirm} fest.

Das Recht gilt auch ohne Vergleich, und die Liste sagt, dass der Code nicht verglichen ist. Steht dort, dass jemand neu unter bekanntem Namen ist, vergleiche, bevor du weitermachst.
