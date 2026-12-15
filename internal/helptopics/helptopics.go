// Package helptopics holds the help topics that ship inside the binary.
package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

// All returns the topics in the order a newcomer reads them.
func All() []helptopics.Topic {
	return []helptopics.Topic{{
		Name:  "about",
		Short: "What qrelay is and what it is for",
		Text:  about,
	}, {
		Name:  "install",
		Short: "How to install qrelay and keep it up to date",
		Text:  install,
	}}
}

const about = `qrelay connects machines that cannot reach each other through a server you run
yourself. Only admitted members get in, and the server never sees the content
of a connection.

One program has two roles:
- Client: the default. It connects this machine to a relay, offers the
  services you share and reaches the services others share with you.
- Server: admits the members and passes encrypted connections between their
  clients.

qrelay is not a VPN: it adds no network interface and no routes, and it opens
only the services that are shared.

More help:
- qrelay --help: all commands and help topics
- qrelay <command> --help: one command
- qrelay help <topic>: one help topic`

const install = `Linux, macOS and WSL:

  curl -fsSL https://github.com/castrowithcee/qatlas-relay/releases/latest/download/install.sh | sh && ~/.local/bin/qrelay service install client

Windows, in PowerShell:

  & { $ErrorActionPreference = 'Stop'; irm https://github.com/castrowithcee/qatlas-relay/releases/latest/download/install.ps1 | iex; & "$env:LOCALAPPDATA\Programs\qrelay\bin\qrelay.exe" service install client }

This installs qrelay for your user only and needs no administrator rights. Then
it starts the client, now and whenever you sign in. The command can be repeated.
An invitation to a relay is a command that does the same and joins. The
installer checks the signature and the checksum of the release before it changes
anything; for that it needs ssh-keygen, which is part of OpenSSH.

For one version, such as a release candidate, set QRELAY_VERSION, for example
QRELAY_VERSION=v1.2.3-rc.1, in front of sh or as $env:QRELAY_VERSION.

For the whole system, only if every user of the machine shall have qrelay or it
runs as a service of the system under Linux. This needs administrator rights,
also for every update:

  curl -fsSL https://github.com/castrowithcee/qatlas-relay/releases/latest/download/install.sh | sudo env QRELAY_INSTALL_PREFIX=/usr/local sh

  In a PowerShell opened as administrator:
  $env:QRELAY_INSTALL_PREFIX = "$env:ProgramFiles\qrelay"
  irm https://github.com/castrowithcee/qatlas-relay/releases/latest/download/install.ps1 | iex

Windows adds the folder to the PATH of the installing user only.

Updates:
- qrelay update --list: the releases to choose from
- qrelay update: install the newest release`
