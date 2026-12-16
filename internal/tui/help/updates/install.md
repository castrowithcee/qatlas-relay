---
title: Installing a version
order: 1
keywords: [install, version, older, candidate, signature]
screens: [dialog/update.install]
---
- **install:** downloads the version, checks its signature and puts it in place of the installed one. If anything goes wrong before that, the installed version stays. The new version runs once you quit qrelay and start it again.
- **cancel:** nothing changes.

The question says if the version is older than the running one or a release candidate for trying out, and if other running qrelay processes keep the old version until they restart.

If you quit during the download, it stops. A replacement that has begun runs to its end first.

For other ways to install and update see "qrelay help install" in the shell.
