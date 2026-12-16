---
title: Opening and closing a port
order: 1
keywords: [open, close, number, service, person, machine]
screens: [form/port, dialog/port.close]
---
# The fields

- **Service:** the service that the port leads to. If you manage the client, you choose from the rights that this machine got. Otherwise you enter the names of the service, the person and the machine.
- **Port:** a number, if a program needs a certain one. Empty takes a free one.

"open port" opens the port at once. Its address then stands in the list, for the program to connect to. "cancel" opens none. Go to the next field with {tab.next}.

# Closing

- **close port:** its connections end, and it does not open again when the client starts. The right stays.
- **cancel:** the port stays open.

SSH needs no port. See "qrelay help ssh" in the shell.
