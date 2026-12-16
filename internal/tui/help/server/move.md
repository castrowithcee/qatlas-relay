---
title: Moving the server
order: 3
keywords: [move, export, import, file, password, backup]
screens: [form/server.move]
---
A server moves in an encrypted file, with its key, members, groups and rights. The members need no new invitation.

1. Export the server on the machine where it runs.
2. Bring the file to the new machine and import it there.
3. Remove the server on the old machine.
4. Let the domain lead to the new machine. The clients follow on their own.
5. Delete the file.

# The fields

- **Do:** export or import. You can export only a server that you manage here.
- **File:** a path on this machine. An export makes a new file.
- **Password:** encrypts the file and opens it again. An export asks for it twice. Whoever has the file and the password can pose as this server, so keep them apart.

# The answers

- **continue:** writes the file, or opens it and shows what the import would change. You are asked once more before that happens. An import replaces a server that this machine has.
- **cancel:** changes nothing.
