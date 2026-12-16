---
title: Der Server dieses Rechners
keywords: [Server, Betrieb, Domain, Proxy, Port 443]
---
Der Server lässt die Mitglieder des Relays hinein und gibt ihre Verbindungen weiter. Er sieht nie den Inhalt.

# Was du siehst

Die Seite zeigt die Adresse, unter der Clients den Server erreichen, wer davor Port 443 bedient und ob sein Dienst läuft. Sie sagt auch, ob du den Server verwalten darfst: Das dürfen root und die Mitglieder seiner Gruppe.

# Was du tun kannst

- Richte den Server mit {set.server} ein. Später ändert dieselbe Taste die Domain oder wer Port 443 bedient.
- Ziehe den Server mit {server.move} auf einen anderen Rechner um oder hole einen hierher.

Beides braucht Adminrechte, und nichts ändert sich, bevor du zustimmst.

Soll dieser Rechner auch Client sein, tritt mit {relay.join} einem Relay bei.
