---
title: Updates
order: 6
keywords: [update, version, release, install]
screens: [client-updates, server-updates]
---
# Updates

The page shows the installed version and the releases you can install.

- Mark a release with {up} and {down} or a click, and install it with {enter} or a second click. You are asked before anything changes.
- Read the releases again with {reload}.
- An older release or a release candidate is installed only when you choose it.

qrelay also installs a newer stable release by itself, once no connection runs through this machine. Switch that on or off with {set.auto}. While it is off, qrelay only tells you about new releases. If an update waits for a connection to end, the status page says so.

When the server needs a newer version of this machine, a warning stands on every page.

qrelay checks the signature of a release before it installs it. If anything goes wrong, the installed version stays. The new version runs once you start qrelay again.

If qrelay is installed for the whole system, updating it and the switch for automatic updates need administrator rights.
