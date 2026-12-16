---
title: The server of this machine
order: 3
keywords: [server, operation, domain, proxy, port 443]
screens: [server-operation]
---
The server admits the members of the relay and passes their connections on. It never sees the content.

# What you see

The page shows the address at which clients reach the server, who serves port 443 in front of it, and whether its service runs. It also says whether you may manage the server: root and the members of its group may.

# What you can do

- Set the server up with {set.server}. Later the same key changes the domain or who serves port 443.
- Move the server to another machine with {server.move}, or bring one here.

Both need administrator rights, and nothing changes before you agree.

If this machine shall be a client as well, join a relay with {relay.join}.
