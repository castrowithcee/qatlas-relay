package main

import (
	"os"

	"golang.org/x/term"

	"github.com/castrowithcee/qatlas-relay/internal/cli"
	"github.com/castrowithcee/qatlas-relay/internal/tui"
)

func main() {
	var interactive func() error
	if term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
		interactive = func() error { return tui.Run(os.Stdout, os.Environ()) }
	}
	os.Exit(cli.RunWith(os.Args[1:], os.Stdout, os.Stderr, interactive))
}
