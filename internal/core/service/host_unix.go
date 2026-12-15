//go:build !windows

package service

import (
	"context"
	"os"
)

const adminStep = "Repeat the command with sudo."

// AsAdmin is the command line that starts program with administrator rights.
func AsAdmin(program string) string { return "sudo " + program }

func isAdmin() bool { return os.Geteuid() == 0 }

func (h host) manager() manager {
	if h.goos == "darwin" {
		return daemons{h}
	}
	return systemd{h}
}

// underManager runs the work of a service. systemd and launchd stop it with a signal, which ends ctx.
func underManager(ctx context.Context, work func(context.Context) error) error { return work(ctx) }
