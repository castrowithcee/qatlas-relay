package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func newJoinCommand(program *cobracli.Program) *cobra.Command {
	var name, modeName string
	cmd := &cobra.Command{
		Use:   "join INVITATION",
		Short: "Join a relay with an invitation",
		Long: `Join a relay with an invitation. The operator of the relay sends it as a command
that also installs qrelay; this is its last part.

This machine makes a key of its own, which never leaves it, and remembers the
key of the server. It belongs to one relay. Repeating the command after an
interruption is safe.

If you have other machines in the relay, this one uses your rights only after
you have confirmed it on one of them, see "qrelay help machine confirm".

The output names the requests for access that wait for you, such as those of the
invitation. Joining opens nothing: you answer them with "qrelay request".

It needs no administrator rights: the client belongs to the signed-in user. If
it does not run yet, this sets it up, so that it starts now and whenever you sign
in, see "qrelay help service install". On a machine whose client runs as a
service of the system, that one joins unless you choose with --mode.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			mode, err := serviceMode(c.Context(), state.RoleClient, modeName)
			if err != nil {
				return failure(err)
			}
			joined, err := service.Join(c.Context(), mode, control.JoinRequest{Invitation: args[0], Name: name})
			if err != nil {
				return failure(err)
			}
			// A join that worked stays one, whatever the look for requests says.
			requests, lookup := service.WaitingRequests(c.Context(), mode, joined)
			return writeJoined(c.OutOrStdout(), program.Format(), joined, requests, lookup)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Name that others see for this machine; default: the name of the system")
	cmd.Flags().StringVar(&modeName, "mode", "", "Which client joins: user or system; default: user")
	return cmd
}

// writeJoined tells what came of a join. requests wait for an answer; lookup is why they could not be looked up.
func writeJoined(w io.Writer, format output.Format, joined service.Joined, requests []client.AccessRequest, lookup error) error {
	if format != output.FormatTable {
		var problem any
		if joined.Idle != nil {
			problem = joined.Idle.Error()
		}
		return output.Encode(w, format, output.Object{Fields: []output.Field{{Name: "relay", Value: joined.Address},
			{Name: "code", Value: joined.Code}, {Name: "waiting", Value: joined.Unconfirmed},
			{Name: "running", Value: joined.Idle == nil}, {Name: "problem", Value: problem},
			{Name: "requests", Value: waitingRows(format, requests)}}})
	}
	text := fmt.Sprintf("This machine belongs to the relay at %s now.\n", joined.Address)
	if joined.Unconfirmed {
		text += unconfirmedText(joined.Code) + "\n"
	}
	if joined.Idle != nil {
		text += "The client does not run yet: " + joined.Idle.Error() + ".\n"
		if e, ok := errors.AsType[*core.Error](joined.Idle); ok {
			text += e.NextStep + "\n"
		}
		text += "Then start it with: qrelay service install client\n"
	}
	if lookup != nil {
		text += "Whether requests for access wait for you is not known yet. See them with: qrelay request list\n"
	}
	if _, err := io.WriteString(w, text); err != nil || len(requests) == 0 {
		return err
	}
	rows := output.Collection{Columns: []string{"id", "asker", "for", "service", "reason"}}
	for _, r := range requests {
		row := requestRow(r)
		row["id"] = shortID(r.ID)
		rows.Rows = append(rows.Rows, row)
	}
	if _, err := fmt.Fprintf(w, "\n%s\n\n", waitingRequestsText(len(requests))); err != nil {
		return err
	}
	if err := output.Encode(w, format, rows); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\nAnswer on the machine that shares the service: \"qrelay request confirm ID --service NAME\"\n"+
		"or \"qrelay request decline ID\". Nothing is open until you confirm.\n")
	return err
}

func waitingRows(format output.Format, requests []client.AccessRequest) any {
	var rows []output.Row
	var text []string
	for _, r := range requests {
		rows = append(rows, requestRow(r))
		text = append(text, fmt.Sprintf("%s: %q for %q", shortID(r.ID), r.Service, r.For.Name))
	}
	return nested(format, rows, strings.Join(text, "; "))
}

// unconfirmedText says how a machine gets the rights of its person.
func unconfirmedText(code string) string {
	return "It waits until you confirm it on another machine of yours. Compare the code there with this one:\n  " + code
}

func newMachineCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "machine",
		Short: "See your machines in the relay and confirm new ones",
		Long: `See your machines in the relay and confirm new ones.

These commands need the running client, the right to manage it and its
connection, see "qrelay status".`,
	}
	dial := modeFlag(cmd, "client", service.DialManagedClient, service.DialClient)
	cmd.AddCommand(newMachineListCommand(program, dial),
		newDecisionCommand(program, dial, control.OpConfirm), newDecisionCommand(program, dial, control.OpReject))
	return cmd
}

func newMachineListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show your machines and those that wait for your confirmation",
		RunE: func(c *cobra.Command, _ []string) error {
			status, err := connectionOf(c.Context(), dial)
			if err != nil {
				return failure(err)
			}
			if program.Format() == output.FormatTable && len(status.Machines) == 0 {
				text := "The client is not connected. See why with: qrelay status"
				if status.Unconfirmed {
					text = "This machine sees your other ones once it is confirmed.\n" + unconfirmedText(status.Code)
				}
				_, err := fmt.Fprintln(c.OutOrStdout(), text)
				return err
			}
			rows := output.Collection{Columns: []string{"name", "this", "online", "waiting", "code"}}
			waiting := false
			for _, m := range status.Machines {
				waiting = waiting || m.Waiting
				rows.Rows = append(rows.Rows, output.Row{"name": m.Name, "this": m.This, "online": m.Online, "waiting": m.Waiting, "code": m.Code})
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), rows); err != nil || !waiting || program.Format() != output.FormatTable {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), "\n"+waitingText)
			return err
		},
	}
}

const waitingText = `A machine waits for your confirmation. Compare its code with the one it shows itself:
if both are the same and it is yours, use "qrelay machine confirm CODE", else
"qrelay machine reject CODE".`

func connectionOf(ctx context.Context, dial finder) (client.Status, error) {
	running, err := dial(ctx)
	if err != nil {
		return client.Status{}, err
	}
	var status control.Status
	err = control.Call(ctx, running, control.OpStatus, nil, &status)
	return status.Connection, err
}

// newDecisionCommand returns the command for op, which confirms or rejects a waiting machine.
func newDecisionCommand(program *cobracli.Program, dial finder, op control.Operation) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "confirm CODE",
		Short: "Confirm that a waiting machine is yours",
		Long: `Confirm that a waiting machine is yours. From then on it uses your rights.

Take the code from the screen of the new machine, where "qrelay status" shows
it, not from this one. The operator of the relay makes the invitations, so only
this comparison tells your machine from a foreign one.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err == nil {
				err = control.Decide(c.Context(), running, op, args[0])
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "code", Value: args[0]}, {Name: "confirmed", Value: op == control.OpConfirm}}})
			}
			text := "The machine is confirmed and uses your rights now."
			if op == control.OpReject {
				text = "The machine is rejected and removed from the relay."
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), text)
			return err
		},
	}
	if op == control.OpReject {
		cmd.Use, cmd.Short = "reject CODE", "Remove a waiting machine that is not yours"
		cmd.Long = `Remove a waiting machine that is not yours, or whose code differs from the one it
shows. Its key never comes in again. Tell the operator of the relay when you did
not expect it.`
	}
	return cmd
}
