---
title: Ports
order: 8
keywords: [port, forward, address, localhost, user, refused]
screens: [client-ports]
---
A port leads a program of this machine to a service of another one that you have a right to. The program connects to the address in the list, such as 127.0.0.1:8080.

Every user of this machine can reach the address, so the client checks for each connection which user it belongs to. A client that runs for you lets only you in. A client that runs as a service of the system lets in who opened the port and manages the client, and the users to whom the right is assigned. A connection without a certain user is turned away.

- Open a port with {new}.
- Mark a port with {up} and {down}. Above the list you see why it is not open and which connection it turned away last.
- Close the marked port with {delete}.
- Check with {test} whether the service behind the marked port takes connections. The result shows above the list with its time.
- Read the list again with {reload}.

A port stays until you close it and opens again when the client starts. Under Windows a client that runs as a service of the system opens no ports.

SSH needs no port. See "qrelay help ssh" in the shell.
