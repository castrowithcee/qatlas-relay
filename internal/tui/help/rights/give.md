---
title: Giving a right and taking it back
order: 1
keywords: [give, person, group, contact text, machine, take back]
screens: [form/right.give, dialog/right.group, dialog/right.revoke]
---
# The fields

- **Service:** one of the services that this machine shares.
- **To:** somebody you see already, a whole group, or the person below. The field is missing while you see nobody.
- **Person:** paste the contact text that the person sent you. For somebody you see, the name is enough. Leave it empty if you chose somebody above.
- **For:** all machines of the person, also later ones, or a single one.
- **Machine:** only for a single one, its name or code. Empty means the one that showed the contact text.

"give a right" lets the person in at once and then shows their security code to compare. "cancel" gives none.

# A group

You see the persons before anybody gets a right.

- **give a right:** each person in the group gets a right of their own. Whoever joins the group later has none.
- **cancel:** leads back to the form.

# Taking back

- **take back:** nobody can connect with the right any more. Connections that are open go on.
- **cancel:** the right stays.

For SSH see "qrelay help ssh" in the shell.
