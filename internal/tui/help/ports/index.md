---
title: Ports
order: 7
keywords: [port, forward, address, localhost, user, refused]
screens: [client-ports]
---
# Ports

A port leads a program of this machine to a service of another one that you have a right to. The program connects to the address in the list, such as 127.0.0.1:8080. SSH needs no port.

Every user of this machine can reach the address, so the client checks for each connection which user it belongs to. A client that runs for you lets only you in. A client that runs as a service of the system lets in who opened the port and manages the client, and the users to whom the right is assigned. A connection without a certain user is turned away.

- Open a port with {new}. Choose the service and, if a program needs a certain one, the number of the port.
- Mark a port with {up} and {down}. Above the list you see why it is not open and which connection it turned away last.
- Close the marked port with {delete}. Its connections end.
- Read the list again with {reload}.

A port stays until you close it and opens again when the client starts. Under Windows a client that runs as a service of the system opens no ports.

In the form, go to the next field with {tab.next}, save with {save} and close it without a change with {back}.
