---
title: Shared services
order: 6
keywords: [share, service, target, port, ssh]
screens: [client-shares]
---
A shared service has a name that others see and a target on this machine, such as the name ssh and the target 127.0.0.1:22. Under Linux and macOS the target can also be a Unix socket. The target stays on this machine. A new machine shares nothing.

Sharing a service lets nobody in yet. Only someone you give a right to can reach it.

- Share a service with {new}.
- Mark a service with {up} and {down} or a click, and change its target with {enter} or a double click.
- Stop sharing the marked service with {delete}.
- Check with {test} whether the marked service takes connections. The result shows above the list with its time.
- Read the list again with {reload}.

For SSH see "qrelay help ssh" in the shell.
