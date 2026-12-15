---
title: Rights
order: 6
keywords: [right, access, contact, code, compare, revoke]
screens: [client-rights]
---
# Rights

A right lets one person reach one service of one machine, and in this direction only. It is given on the machine that shares the service and holds at once. The operator of the relay sees every right and can take it back, but cannot give one.

- Give a right with {new}. Choose the service and paste the contact text of the person. Somebody you see already you can choose instead, or name: the operator, whoever a right connects you with, and the persons of a group that lets you see each other.
- Choose a group to give each person in it a right of their own at once. You see the persons before you agree. Whoever joins the group later has no right.
- Open the security code of the marked right with {enter}.
- Take the marked right back with {delete}. Connections that are open go on.
- Read the list again with {reload}.

# Contact text

To get a right, open your own contact text with {copy} and send it to the owner of the machine. It only says who you are. It holds no secret and opens nothing. "qrelay contact" shows it in the shell.

# Using a right

Programs reach the service through "qrelay connect SERVICE PERSON MACHINE" in the shell. "qrelay help ssh" shows the entry for the configuration of SSH.

Where the client runs as a service of the system, {edit} chooses which users of this machine may connect with the marked right. Nobody may at first, except whoever manages the client. Each user also needs the group that the program names.

# Comparing the code

Names come from the server, and only the security code tells a person from an impostor. Compare it over another channel, such as a call: the code in the list has to be the one that the other person sees at their own contact text. Then keep that with {machine.confirm}.

The right holds without it, and the list says that the code is not compared. If it says that somebody is new under a known name, compare before you go on.
