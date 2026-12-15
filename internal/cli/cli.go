// Package cli defines the command surface of the qrelay binary. Commands stay thin adapters: they parse
// options and call the core, and leave errors and exit codes to the kit.
package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-relay/internal/helptopics"
)

// version is overridden at build time with
// -ldflags "-X github.com/castrowithcee/qatlas-relay/internal/cli.version=<v>".
var version = "dev"

// Run executes the command line against the given streams and returns the process exit code. It never
// terminates the process, so callers and tests share the same path.
func Run(args []string, stdout, stderr io.Writer) int {
	root := &cobra.Command{
		Use:   "qrelay",
		Short: "Connect machines that cannot reach each other through a server you run",
	}
	program, err := cobracli.New(root, cobracli.Options{Version: version, Topics: helptopics.All()})
	if err != nil {
		_, _ = io.WriteString(stderr, "qrelay: "+err.Error()+"\n")
		return 1
	}
	root.AddCommand(newStatusCommand(program), newVersionCommand(program), newManpageCommand(program))
	return program.Execute(args, stdout, stderr)
}
