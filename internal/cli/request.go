package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

func newRequestCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "request",
		Short: "Ask for access to a service, and answer who asks you",
		Long: `Ask somebody for a right to one of their services, and answer those who ask you.

A request is no right and opens nothing. Whom it asks answers it on the machine
that shares the service: with "confirm", which gives a right as "qrelay right
give" does, or with "decline". A request that nobody answers expires.

These commands need the running client and the right to manage it, see qrelay
status.`,
	}
	dial := clientFlag(cmd)
	cmd.AddCommand(newRequestListCommand(program, dial), newRequestAskCommand(program, dial), newRequestConfirmCommand(program, dial),
		newRequestEndCommand(program, dial, "decline", "Refuse a request that asks you", "declined", control.DeclineAccess),
		newRequestEndCommand(program, dial, "withdraw", "Take back a request that you made", "withdrawn", control.WithdrawAccess))
	return cmd
}

var requestColumns = []string{"id", "direction", "state", "asker", "asker_code", "asked", "asked_code", "for", "for_code",
	"compared", "suspicious", "service", "reason", "created", "expires", "ended"}

// requestRow is r for a program to read. compared and suspicious are about who gets the right.
func requestRow(r client.AccessRequest) output.Row {
	direction := "made"
	if r.Incoming {
		direction = "received"
	}
	row := output.Row{"id": r.ID, "direction": direction, "state": r.State, "asker": r.Asker.Name, "asker_code": r.Asker.Code,
		"asked": r.Asked.Name, "asked_code": r.Asked.Code, "for": r.For.Name, "for_code": r.For.Code,
		"compared": r.For.Compared, "suspicious": r.For.Suspicious, "service": r.Service, "reason": r.Reason}
	// A request that the server has not shown yet has no times.
	if !r.Created.IsZero() {
		row["created"], row["expires"] = r.Created.Format(time.RFC3339), r.Expires.Format(time.RFC3339)
	}
	if r.Ended != nil {
		row["ended"] = r.Ended.Format(time.RFC3339)
	}
	return row
}

func newRequestListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the requests you made and got",
		Long: `Show the requests you made and got, the oldest first. The direction is "made" or
"received", and the state open, fulfilled, declined, withdrawn or expired. An
ended request stays in the list for a while. The list is empty while the client is
not connected.`,
		RunE: func(c *cobra.Command, _ []string) error {
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			list, err := control.AccessRequests(c.Context(), running)
			if err != nil {
				return failure(err)
			}
			table := program.Format() == output.FormatTable
			if len(list) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "You made and got no requests for access.")
				return err
			}
			rows := output.Collection{Columns: requestColumns}
			if table {
				rows.Columns = []string{"id", "direction", "state", "asker", "asked", "for", "service", "reason", "expires"}
			}
			for _, r := range list {
				row := requestRow(r)
				if table {
					row["id"], row["expires"] = shortID(r.ID), shownTime(r.Expires)
				}
				rows.Rows = append(rows.Rows, row)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

func newRequestAskCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var r client.AskRequest
	cmd := &cobra.Command{
		Use:   "ask PERSON SERVICE",
		Short: "Ask a person for a right to one of their services",
		Long: `Ask a person for a right to one of their services, for yourself or with --for for
somebody else. Both are people you see, see "qrelay right people", named by the
name or the security code.

SERVICE says what you want, such as ssh. You do not see the services of others,
so it is only text for them: they choose what they open.

  qrelay request ask Ada ssh --reason "to fix the backup"
  qrelay request ask Ada web --for Bob`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			r.Person, r.Service = args[0], args[1]
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			made, err := control.Ask(c.Context(), running, r)
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				row := requestRow(made)
				var fields []output.Field
				for _, name := range requestColumns {
					fields = append(fields, output.Field{Name: name, Value: row[name]})
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
			}
			return writeAsked(c.OutOrStdout(), r.Person, made)
		},
	}
	cmd.Flags().StringVar(&r.For, "for", "", "Who gets the right, if not you, by name or security code")
	cmd.Flags().StringVar(&r.Reason, "reason", "", "A short reason, which the person sees")
	return cmd
}

func writeAsked(w io.Writer, person string, r client.AccessRequest) error {
	_, err := fmt.Fprintf(w, "%s was asked. The request is %s; it opens nothing until %s confirms it.\n",
		cmp.Or(r.Asked.Name, person), shortID(r.ID), cmp.Or(r.Asked.Name, person))
	return err
}

// newRequestEndCommand returns a command that ends an open request without a right.
func newRequestEndCommand(program *cobracli.Program, dial finder, use, short, done string,
	end func(context.Context, control.Dialer, string) error) *cobra.Command {
	return &cobra.Command{
		Use:   use + " ID",
		Short: short,
		Long:  short + `. "qrelay request list" shows the ID.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err == nil {
				err = end(c.Context(), running, args[0])
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "id", Value: args[0]}, {Name: "state", Value: done}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "The request is %s.\n", done)
			return err
		},
	}
}
