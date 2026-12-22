package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func newLeaveCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	var modeName string
	var all bool
	cmd := &cobra.Command{
		Use:   "leave",
		Short: "Leave the relay with this machine or with all of yours",
		Long: `Leave the relay with this machine, or with --all-machines with all machines of
yours. It takes effect at once: open connections end, the rights that the
machine gave and had are gone, and its key never comes in again. To come back
you need a new invitation.

If no other confirmed machine of yours is left, you leave as a person, and
machines that still wait for your confirmation go as well.

This machine has to be connected, so the server learns of it. Then the client
is removed from this machine with its key, the list of its shared services and
everything else it kept. A client that runs as a service of the system is
removed only with administrator rights; without them it runs on without a relay.
Lingering of your user stays enabled, and the command that switches it off is
shown.
On your other machines the client stays and says that it was removed.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			mode, err := serviceMode(c.Context(), state.RoleClient, modeName)
			if err != nil {
				return failure(err)
			}
			question := "Leave the relay with this machine? Its key and the list of its shared services are deleted."
			if all {
				question = "Leave the relay with all your machines? The key of this one and the list of its shared services are deleted."
			}
			return gate.Run(cobracli.Request{Question: question}, func() error {
				left, err := service.Leave(c.Context(), mode, all)
				if err != nil {
					return failure(err)
				}
				return writeLeft(c.OutOrStdout(), program.Format(), left)
			})
		},
	}
	cmd.Flags().BoolVar(&all, "all-machines", false, "Leave with all your machines")
	cmd.Flags().StringVar(&modeName, "mode", "", "Which client leaves: user or system; default: user")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func writeLeft(w io.Writer, format output.Format, left service.Left) error {
	if format != output.FormatTable {
		var problem any
		if left.Problem != nil {
			problem = left.Problem.Error()
		}
		return output.Encode(w, format, output.Object{Fields: []output.Field{{Name: "mode", Value: string(left.Mode)},
			{Name: "client_removed", Value: !left.Stays && left.Problem == nil}, {Name: "problem", Value: problem},
			{Name: "disable_linger", Value: left.DisableLinger}}})
	}
	text := "This machine left the relay, and its client is removed."
	switch {
	case left.Problem != nil:
		text = "This machine left the relay, but its client could not be removed: " + left.Problem.Error() + "."
		if e, ok := errors.AsType[*core.Error](left.Problem); ok {
			text += "\n" + e.NextStep
		}
	case left.Stays && left.Mode == state.ModeSystem:
		text = "This machine left the relay. Its client still runs as a service of the system, without a relay. Remove it with:\n  " +
			service.AsAdmin("qrelay") + " service remove client --mode system"
	case left.Stays:
		text = "This machine left the relay. The client that you started yourself still runs, without a relay."
	}
	if left.DisableLinger != "" {
		text += "\n" + lingerStays(left.DisableLinger)
	}
	_, err := fmt.Fprintln(w, text)
	return err
}

func newMemberRemoveCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var gate *cobracli.Gate
	var r server.Removal
	cmd := &cobra.Command{
		Use:   "remove PERSON",
		Short: "Remove a person or one of their machines from the relay",
		Long: `Remove a person with all their machines from the relay, or with --machine one
machine. It takes effect at once: open connections end, the rights that the
removed one gave and had are gone, and its key never comes in again. Only a new
invitation lets the person or the machine in again.

PERSON is the name or the security code, and so is the machine. Without its last
confirmed machine a person is removed as well, because nobody is left who could
confirm another one.

  qrelay member remove Ada
  qrelay member remove Ada --machine phone`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			r.Person = args[0]
			question := fmt.Sprintf("Remove %s with all machines from the relay?", r.Person)
			if c.Flags().Changed("machine") {
				if r.Machine == "" {
					return failure(&core.Error{Code: output.CodeUsage, Message: "--machine needs the name or the security code of a machine",
						NextStep: "Leave it out to remove the person with all machines."})
				}
				question = fmt.Sprintf("Remove the machine %s of %s from the relay?", r.Machine, r.Person)
			}
			return gate.Run(cobracli.Request{Question: question}, func() error {
				relay, err := dial(c.Context())
				if err != nil {
					return failure(err)
				}
				done, err := control.Remove(c.Context(), relay, r)
				if err != nil {
					return failure(err)
				}
				return writeRemoved(c.OutOrStdout(), program.Format(), done)
			})
		},
	}
	cmd.Flags().StringVar(&r.Machine, "machine", "", "Remove only this machine of the person, by name or security code")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func writeRemoved(w io.Writer, format output.Format, done server.Removed) error {
	names := strings.Join(done.Machines, ", ")
	if format != output.FormatTable {
		var machines any = done.Machines
		if format == output.FormatCompact {
			machines = names // compact cannot hold a list
		}
		return output.Encode(w, format, output.Object{Fields: []output.Field{{Name: "person", Value: done.Person},
			{Name: "person_removed", Value: done.Whole}, {Name: "machines", Value: machines}}})
	}
	text := fmt.Sprintf("The machine %s of %s is removed.", names, done.Person)
	if done.Whole {
		text = fmt.Sprintf("%s is removed with: %s.", done.Person, names)
	}
	_, err := fmt.Fprintln(w, text)
	return err
}
