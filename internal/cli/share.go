package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

func newShareCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "share",
		Short: "Choose which services of this machine others can reach",
		Long: `Choose which services of this machine others can reach.

A shared service has a name that others see and a target on this machine, such
as the name ssh and the target 127.0.0.1:22. The relay learns the name only. A
new machine shares nothing.

Sharing a service lets nobody in yet: only someone you give a right to can
reach it, see "qrelay right give --help". These commands need the running client
and the right to manage it, see qrelay status.`,
	}
	dial := modeFlag(cmd, "client", service.DialManagedClient, service.DialClient)
	cmd.AddCommand(newShareListCommand(program, dial), newShareSetCommand(program, dial, control.OpAddShare),
		newShareSetCommand(program, dial, control.OpChangeShare), newShareRemoveCommand(program, dial),
		newShareCheckCommand(program, dial))
	return cmd
}

// changeShare sends op to the client that dial finds.
func changeShare(ctx context.Context, dial finder, op control.Operation, s shares.Share) (shares.Share, error) {
	client, err := dial(ctx)
	if err != nil {
		return s, failure(err)
	}
	s, err = control.ChangeShare(ctx, client, op, s)
	return s, failure(err)
}

const socketHelp = `The running client has to be able to open the socket, so it runs under the user
of the service. Under Linux the service of the system sees no homes, /tmp or
/run/user. The client remembers who owns the socket and connects only while it
is still theirs and that user or root answers there.

A socket that gives practically root, such as the one of Docker, is shared only
after you confirm it, or with --yes. A Unix socket knows no reset: where a
connection breaks off, the service sees an ordinary end of the data.`

// changeShareAsking sends op, and asks before a socket is shared that the client says gives practically root.
func changeShareAsking(ctx context.Context, gate *cobracli.Gate, dial finder, op control.Operation, s shares.Share) (shares.Share, error) {
	done, err := changeShare(ctx, dial, op, s)
	var refused *core.Error
	if !errors.As(err, &refused) || refused.Reason != string(shares.Powerful) {
		return done, err
	}
	asked := false
	answer := gate.Run(cobracli.Request{Question: refused.Message + ". Share it anyway?"}, func() error {
		asked = true
		s.Confirmed = true
		done, err = changeShare(ctx, dial, op, s)
		return nil
	})
	var unasked *kitcli.Failure
	// Where nobody can be asked, the refusal of the client says more than that of the question.
	if answer != nil && !asked && !(errors.As(answer, &unasked) && unasked.Code == output.CodeConfirmationRequired) {
		return done, answer
	}
	return done, err
}

func newShareListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the shared services",
		RunE: func(c *cobra.Command, _ []string) error {
			client, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			items, err := control.Shares(c.Context(), client)
			if err != nil {
				return failure(err)
			}
			if len(items) == 0 && program.Format() == output.FormatTable {
				_, err := fmt.Fprintln(c.OutOrStdout(), "This machine shares nothing.")
				return err
			}
			rows := output.Collection{Columns: []string{"name", "target"}}
			for _, s := range items {
				rows.Rows = append(rows.Rows, output.Row{"name": s.Name, "target": s.Target})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

// newShareSetCommand returns the command for op, which adds or changes a share.
func newShareSetCommand(program *cobracli.Program, dial finder, op control.Operation) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add NAME TARGET",
		Short: "Share a service",
		Long: `Share a service of this machine under a name.

The name has lower-case letters, digits and single hyphens. The target is a TCP
port of this machine, one of its addresses with a port, or under Linux and macOS
the absolute path of a Unix socket:

  qrelay share add ssh 22
  qrelay share add web 127.0.0.1:8080
  qrelay share add runner /run/runner/runner.sock

` + socketHelp,
		Args: cobra.ExactArgs(2),
	}
	var gate *cobracli.Gate
	cmd.RunE = func(c *cobra.Command, args []string) error {
		s, err := changeShareAsking(c.Context(), gate, dial, op, shares.Share{Name: args[0], Target: args[1]})
		if err != nil {
			return err
		}
		if program.Format() != output.FormatTable {
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "name", Value: s.Name}, {Name: "target", Value: s.Target}}})
		}
		_, err = fmt.Fprintf(c.OutOrStdout(), "This machine shares %s: %s\n", s.Name, s.Target)
		return err
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	if op == control.OpChangeShare {
		cmd.Use, cmd.Short = "change NAME TARGET", "Give a shared service another target"
		cmd.Long = `Give a shared service another target. New connections use it at once, open ones
go on. The name cannot change, because rights refer to it.

The target is written as for "qrelay share add". For a Unix socket the client
remembers its owner anew, so this is also the way to accept another owner.`
	}
	return cmd
}

func newShareRemoveCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Stop sharing a service",
		Long: `Stop sharing a service. Nobody can connect to it any more, connections that are
open go on.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			s, err := changeShare(c.Context(), dial, control.OpRemoveShare, shares.Share{Name: args[0]})
			if err != nil {
				return err
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "name", Value: s.Name}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "This machine does not share %s any more.\n", s.Name)
			return err
		},
	}
}
