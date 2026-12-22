---
title: Inviting somebody
order: 2
keywords: [invite, person, machine, command, copy, withdraw]
screens: [form/invitation, dialog/invitation.commands, dialog/invitation.withdraw]
---
# Whom to invite

- **Person:** the name that you and others see.
- **For:** a new person needs a name that no member has. Another machine is for a person who is a member already, under the same name. The person confirms it on a machine they have before it uses any right.

"invite" makes the invitation and shows its command. "cancel" makes none.

# Asking for access

A new person can be asked for access right away. **Asks for** names the services, separated by commas, with one reason. **Access for** says who gets the right: the operator, or another member. The requests open when the person joins, and nothing is open until the person confirms them. The command of the invitation does not mention them.

For a different reason or member for each service, use `qrelay invite add` with `--ask` in the shell.

# The command

Send the command for the system of the person. It installs qrelay where it is missing and joins. Copy it with {copy} for Linux, macOS and WSL, or with {copy.windows} for Windows.

It is shown only now, works once and stops working after a day. Whoever runs it first gets in, so send it on a way that only the person reads.

"close" keeps the invitation and forgets the command.

# Withdrawing

- **withdraw:** nobody can join with the invitation any more. Whoever joined with it already stays.
- **cancel:** the invitation stays open.
