---
title: Members and invitations
order: 3
keywords: [member, person, machine, invite, invitation, code, remove]
screens: [server-members, server-invitations]
---
# Members

A member is a person with all their machines. Every machine has a code, and so has the person. People compare a code over another channel, such as a call, to be sure whom they deal with.

A waiting machine joined with an invitation for another machine, and its person has not confirmed it yet. Until then it uses none of the rights of the person.

# Removing

Mark a machine and open the question with {delete}. {machine.confirm} removes the machine, {delete} the person with all machines. Open connections end at once, the rights given and received are gone, and the key never comes in again. Without the last confirmed machine the person goes as well. Only a new invitation lets them in again.

# Rights between members

Open the rights of all members with {enter} and go back with {back}. Only the owner of a machine gives a right to one of its services. You can end the marked one with {delete}; connections that are open go on.

# Invitations

- Invite a new person, or another machine of a member, with {new}.
- Send the command for the system of the person. Copy it with {copy} for Linux, macOS and WSL, with {copy.windows} for Windows. It installs qrelay where it is missing and joins.
- The command is shown only once, works once and stops working after a day. Whoever runs it first gets in, so send it on a way that only the person reads.
- Withdraw the marked invitation with {delete}.
- Read the list again with {reload}.

Who may do this depends on the server: root and the members of its group may manage it.
