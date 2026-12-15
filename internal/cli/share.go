package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

func newShareCommand(program *cobracli.Program) *cobra.Command {
	var modeName string
	cmd := &cobra.Command{
		Use:   "share",
		Short: "Choose which services of this machine others can reach",
		Long: `Choose which services of this machine others can reach.

A shared service has a name that others see and a target on this machine, such
as the name ssh and the target 127.0.0.1:22. The relay learns the name only. A
new machine shares nothing.

Sharing a service lets nobody in yet: only someone you give a right to can
reach it. These commands need the running client and the right to manage it,
see qrelay status.`,
	}
	cmd.PersistentFlags().StringVar(&modeName, "mode", "", "which client where two run: user or system")
	dial := func(ctx context.Context) (control.Dialer, error) {
		if modeName == "" {
			return service.DialManagedClient(ctx)
		}
		mode, err := service.ParseMode(modeName)
		return service.DialClient(mode), err
	}
	cmd.AddCommand(newShareListCommand(program, dial), newShareSetCommand(program, dial, control.OpAddShare),
		newShareSetCommand(program, dial, control.OpChangeShare), newShareRemoveCommand(program, dial))
	return cmd
}

// clientFinder returns the way to the client that a command is for.
type clientFinder func(context.Context) (control.Dialer, error)

// change sends op to the client that dial finds.
func (dial clientFinder) change(ctx context.Context, op control.Operation, s shares.Share) (shares.Share, error) {
	client, err := dial(ctx)
	if err != nil {
		return s, failure(err)
	}
	s, err = control.ChangeShare(ctx, client, op, s)
	return s, failure(err)
}

func newShareListCommand(program *cobracli.Program, dial clientFinder) *cobra.Command {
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
func newShareSetCommand(program *cobracli.Program, dial clientFinder, op control.Operation) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add NAME TARGET",
		Short: "Share a service",
		Long: `Share a service of this machine under a name.

The name has lower-case letters, digits and single hyphens. The target is a TCP
port of this machine, or one of its addresses with a port:

  qrelay share add ssh 22
  qrelay share add web 127.0.0.1:8080`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			s, err := dial.change(c.Context(), op, shares.Share{Name: args[0], Target: args[1]})
			if err != nil {
				return err
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "name", Value: s.Name}, {Name: "target", Value: s.Target}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "This machine shares %s: %s\n", s.Name, s.Target)
			return err
		},
	}
	if op == control.OpChangeShare {
		cmd.Use, cmd.Short = "change NAME TARGET", "Give a shared service another target"
		cmd.Long = `Give a shared service another target. New connections use it at once, open ones
go on. The name cannot change, because rights refer to it.`
	}
	return cmd
}

func newShareRemoveCommand(program *cobracli.Program, dial clientFinder) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Stop sharing a service",
		Long: `Stop sharing a service. Nobody can connect to it any more, connections that are
open go on.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			s, err := dial.change(c.Context(), control.OpRemoveShare, shares.Share{Name: args[0]})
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
