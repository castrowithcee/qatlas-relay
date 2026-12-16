---
title: Joining a relay
order: 2
keywords: [join, invitation, confirm, code, machine, leave]
screens: [client-status]
---
# Joining

The operator of a relay sends you an invitation: a command for the terminal that installs qrelay and joins. If qrelay is here already, join with {relay.join} and paste the whole command.

This machine makes a key of its own, which never leaves it. It belongs to one relay.

# When the client runs

The client runs for you, without administrator rights: it starts when you sign in and ends when you sign out. Other users of this machine have clients of their own. Start it with {start} and stop it with {stop}; its key and its membership stay.

A client that runs as a service of the system also works while nobody is signed in. Switch between both with {set.mode}. This needs administrator rights; the machine stays the same one in its relay.

# Another machine of yours

If you have other machines in the relay, the new one waits until you confirm it on one of them. The operator makes the invitations, so only you can tell your machine from a foreign one:

- The new machine shows its code on this page.
- Your other machines show the request on the same page. Open it with {machine.check}.
- Compare both codes. If they are the same, confirm with {machine.confirm}. If not, or if you expect no machine, reject it with {reject}.

# Leaving

Leave the relay with {relay.leave}, with this machine or with all of yours. Open connections end, the rights given and received are gone, and the client is removed from this machine with its key and the list of its shared services. If no other confirmed machine of yours is left, you leave as a person. You come back only with a new invitation.

A client that runs as a service of the system stays without a relay until an administrator removes it with "qrelay service remove client --mode system".
