---
title: The client of this machine
order: 2
keywords: [status, client, connection, code, machine, relay]
screens: [client-status]
---
# What you see

The page tells whether this machine is connected to its relay and, if not, why. Below stand the person it belongs to and the code of this machine. A machine belongs to one relay.

If the page says that the server keeps a history of connections, the operator can read who reached which service of whom, when and how much. No content and no IP address is in it. The page says for how long an entry stays. This is the word of the server: you cannot check it. A client of an older release does not show it before its update.

# What you can do

- Join a relay with {relay.join}, as long as this machine belongs to none.
- Start your client with {start} and stop it with {stop}.
- Let the client run without anybody signed in, or only for you, with {set.mode}.
- Decide about a new machine of yours with {machine.check}.
- Leave the relay with {relay.leave}.

# If this machine waits

If you have other machines in the relay, a new one waits until you confirm it on one of them. It shows its code here. Open this page on another machine of yours, compare the code there and confirm. Until then the new machine uses none of your rights.
