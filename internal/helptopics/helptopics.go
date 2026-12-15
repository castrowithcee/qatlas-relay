// Package helptopics holds the help topics that ship inside the binary.
package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

// All returns the topics in the order a newcomer reads them.
func All() []helptopics.Topic {
	return []helptopics.Topic{{
		Name:  "about",
		Short: "What qrelay is and what it is for",
		Text:  about,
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
