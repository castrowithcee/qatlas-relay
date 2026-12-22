---
title: Updates
order: 9
keywords: [update, version, release, install, automatic]
screens: [client-updates, server-updates]
---
The page shows the installed version and the releases you can install.

- Mark a release with {up} and {down} or a click, and install it with {enter} or a double click. You are asked before anything changes.
- Read the releases again with {reload}.
- An older release or a release candidate is installed only when you choose it.

On every other page {update} looks for a newer release.

# Automatic updates

qrelay also installs a newer stable release by itself, once no connection runs through this machine. Switch that on or off with {set.auto}. While it is off, qrelay only tells you about new releases. If an update waits for a connection to end, the page that shows how the role runs says so.

When the server needs a newer version of this machine, a warning stands on every page.

If qrelay is installed for the whole system, updating it and this switch need administrator rights.

For other ways to install and update see "qrelay help install" in the shell.
