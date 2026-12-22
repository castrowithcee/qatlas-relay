---
title: When the client runs
order: 3
keywords: [start, stop, sign in, boot, lingering, service, administrator]
screens: [dialog/client.stop, dialog/client.boot, dialog/client.linger, dialog/client.mode]
---
# Starting and stopping

Your client needs no administrator rights. Once started with {start}, it runs now and whenever you sign in, and ends when you sign out. Other users of this machine have clients of their own.

The question about stopping has two answers:

- **Stop:** the client ends and no longer starts when you sign in. This machine is not connected until you start it again. Its key and its membership stay.
- **cancel:** the client goes on.

# Start at boot

Under Linux your client can also start when the machine boots and keep running after you sign out: {client.boot}, also for a client that runs already. This enables lingering for your user, which applies to all your services, so you are asked first.

- **Enable:** turns lingering on. Where the system leaves that to an administrator, the client keeps starting when you sign in and you see the command for one.
- **cancel:** leaves everything as it is.

Lingering stays on when the client is stopped or removed, because other services of yours may need it. You see the command that switches it off. A home folder that is encrypted and opened only when you sign in keeps the client from starting before that. macOS and Windows have no such option, a service of the system is the way there.

# Without or with sign-in

A client can also be a service of the system. It then starts with the machine and works while nobody is signed in.

- **Switch:** changes to the other way. This needs administrator rights, so the system asks for a password or a permission. The machine stays the same one in its relay.
- **cancel:** leaves everything as it is.
