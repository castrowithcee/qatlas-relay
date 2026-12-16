---
title: When the client runs
order: 3
keywords: [start, stop, sign in, service, administrator]
screens: [dialog/client.stop, dialog/client.mode]
---
# Starting and stopping

Your client needs no administrator rights. Once started with {start}, it runs now and whenever you sign in, and ends when you sign out. Other users of this machine have clients of their own.

The question about stopping has two answers:

- **Stop:** the client ends and no longer starts when you sign in. This machine is not connected until you start it again. Its key and its membership stay.
- **cancel:** the client goes on.

# Without or with sign-in

A client can also be a service of the system. It then starts with the machine and works while nobody is signed in.

- **Switch:** changes to the other way. This needs administrator rights, so the system asks for a password or a permission. The machine stays the same one in its relay.
- **cancel:** leaves everything as it is.
