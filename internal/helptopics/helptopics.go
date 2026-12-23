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
	}, {
		Name:  "ssh",
		Short: "How to use SSH through the relay",
		Text:  ssh,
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
Under Linux "qrelay service install client --at-boot" lets the client start when
the machine boots, unless your home folder is encrypted and opened only when you
sign in.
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

const ssh = `SSH reaches a machine in the relay through "qrelay connect". SSH itself stays as
it is: its keys, its users and its configuration. Nothing listens on a port.

On the machine that you want to reach, where an SSH server runs:

  qrelay share add ssh 22
  qrelay right give ssh CONTACT

CONTACT is the contact text of the person who may connect; "qrelay contact"
shows it on their machine.

On your machine, add this to ~/.ssh/config:

  Host tower
    ProxyCommand qrelay connect ssh Ada tower
    User ada

Then "ssh tower" connects, and so do scp, sftp, rsync and git. The words after
connect are the name of the service, the person and the machine, as
"qrelay right list" shows them. Put a name with spaces in double quotes. User is
your user on the other machine. If SSH does not find qrelay, write its whole path.

SSH checks the key of the other machine as always and remembers it under the
name after Host.

Through a client that runs as a service of the system connect those who manage
it, and the users to whom they assign the right. See
"qrelay right assign --help".`
