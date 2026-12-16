---
title: Local users of a right
order: 3
keywords: [user, local, assign, group, service]
screens: [form/right.users, dialog/right.users.join]
---
Where the client runs as a service of the system, you choose which users of this machine may connect with a right. Nobody may at first, except whoever manages the client.

# The users

Enter the names of the users with commas in between. The list replaces the one before, so whoever is missing from it may no longer connect. An empty list lets nobody in.

"save" holds at once. "cancel" leaves the list as it was.

# The group

Each user also needs the group that the client lets in. For users who are not in it yet, qrelay shows a command. An administrator runs it once for each of them, and then the user signs in again. The group alone opens nothing.

For SSH see "qrelay help ssh" in the shell.
