// Package cli defines the command surface of the qrelay binary. Commands stay thin adapters: they parse
// options and call the core, and leave errors and exit codes to the kit.
package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-relay/internal/core/update"
	"github.com/castrowithcee/qatlas-relay/internal/helptopics"
	"github.com/castrowithcee/qatlas-relay/internal/version"
)

// Run executes the command line against the given streams and returns the process exit code. It never
// terminates the process, so callers and tests share the same path.
func Run(args []string, stdout, stderr io.Writer) int {
	return RunWith(args, stdout, stderr, nil)
}

// RunWith is Run with an action for a call without a command, which shows the help where interactive is nil. The
// caller passes one only when input and output are a terminal. It is a parameter because the command line and the
// terminal interface never import each other.
func RunWith(args []string, stdout, stderr io.Writer, interactive func() error) int {
	update.CleanupLeftovers()
	root := &cobra.Command{
		Use:   "qrelay",
		Short: "Connect machines that cannot reach each other through a server you run",
		Long: `Connect machines that cannot reach each other through a server you run.

Without a command, qrelay opens its interface in a terminal.`,
		RunE: func(c *cobra.Command, _ []string) error {
			if interactive != nil {
				return interactive()
			}
			return c.Help()
		},
	}
	program, err := cobracli.New(root, cobracli.Options{Version: version.Version, Topics: helptopics.All()})
	if err != nil {
		_, _ = io.WriteString(stderr, "qrelay: "+err.Error()+"\n")
		return 1
	}
	root.AddCommand(newStatusCommand(program), newJoinCommand(program), newLeaveCommand(program), newMachineCommand(program), newShareCommand(program),
		newRightCommand(program), newRequestCommand(program), newContactCommand(program), newConnectCommand(program), newPortCommand(program), newServerCommand(program), newInviteCommand(program), newMemberCommand(program), newGroupCommand(program), newServiceCommand(program),
		newUpdateCommand(program),
		newVersionCommand(program), newManpageCommand(program))
	return program.Execute(args, stdout, stderr)
}
