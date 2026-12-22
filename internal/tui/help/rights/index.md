---
title: Rights
order: 7
keywords: [right, access, code, given, received]
screens: [client-rights]
---
A right lets one person reach one service of one machine, and in this direction only. It is given on the machine that shares the service and holds at once. The operator of the relay sees every right and can take it back, but cannot give one.

The list shows the rights that this machine gave and those it got, and whether you compared the code of the other side.

- Give a right with {new}.
- To get one, open your contact text with {copy} and send it to the owner of the machine.
- Open the security code of the marked right with {enter}.
- Take the marked right back with {delete}, if this machine gave it.
- Choose with {edit} which users of this machine may use the marked right. This works where the client runs as a service of the system and only for a right that this machine got.
- Check with {test} whether the service of a marked right that this machine got takes connections. The result shows above the list with its time.
- Read the list again with {reload}.

If the list says that somebody is new under a known name, compare the code before you go on.

How programs use a right stands in "qrelay help ssh" in the shell. A program that needs an address gets a port.
