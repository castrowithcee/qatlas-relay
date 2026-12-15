---
title: Joining a relay
order: 2
keywords: [join, invitation, confirm, code, machine]
screens: [client-status]
---
# Joining

The operator of a relay sends you an invitation: a command for the terminal that installs qrelay and joins. If qrelay is here already, join with {relay.join} and paste the whole command.

This machine makes a key of its own, which never leaves it. It belongs to one relay.

# Another machine of yours

If you have other machines in the relay, the new one waits until you confirm it on one of them. The operator makes the invitations, so only you can tell your machine from a foreign one:

- The new machine shows its code on this page.
- Your other machines show the request on the same page. Open it with {machine.check}.
- Compare both codes. If they are the same, confirm with {machine.confirm}. If not, or if you expect no machine, reject it with {delete}.
