---
title: Sharing a service
order: 1
keywords: [share, name, target, address, port, stop]
screens: [form/share, dialog/share.remove]
---
# The fields

- **Name:** what others see, such as ssh or web-2. It stays for good, because rights refer to it.
- **Target:** where the service listens on this machine: a port such as 22, or one of its addresses with a port, such as 127.0.0.1:22. An address of another machine is refused.

"save" shares the service at once, or changes its target for new connections. Nobody gets in without a right. "cancel" changes nothing. Go to the next field with {tab.next}.

# Stopping

- **stop sharing:** nobody can connect to the service any more. Connections that are open go on.
- **cancel:** the service stays shared.

For SSH see "qrelay help ssh" in the shell.
