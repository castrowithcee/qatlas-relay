---
title: Sharing a service
order: 1
keywords: [share, name, target, address, port, stop]
screens: [form/share, dialog/share.remove, dialog/share.confirm]
---
# The fields

- **Name:** what others see, such as ssh or web-2. It stays for good, because rights refer to it.
- **Target:** where the service listens on this machine: a port such as 22, or one of its addresses with a port, such as 127.0.0.1:22. An address of another machine is refused.

"save" shares the service at once, or changes its target for new connections. Nobody gets in without a right. "cancel" changes nothing. Go to the next field with {tab.next}.

# Unix sockets

Under Linux and macOS the target can be the absolute path of a Unix socket. The running client has to be able to open it, so it runs under the user of the service. Under Linux the system service sees no homes, /tmp or /run/user. The client remembers who owns the socket and connects only while it is still theirs and that user or root answers there. "save" remembers the owner anew.

A socket that gives practically root, such as the one of Docker, is shared only after you choose "share anyway". A Unix socket knows no reset: where a connection breaks off, the service sees an ordinary end of the data.

# Stopping

- **stop sharing:** nobody can connect to the service any more. Connections that are open go on.
- **cancel:** the service stays shared.

For SSH see "qrelay help ssh" in the shell.
