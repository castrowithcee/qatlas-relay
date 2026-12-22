package cli

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func clientFlag(cmd *cobra.Command) finder {
	return modeFlag(cmd, "client", service.DialManagedClient, service.DialClient)
}

func newRightCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "right",
		Short: "Choose who may reach the services of this machine",
		Long: `Choose who may reach the services that this machine shares, and see what you may
reach on others.

A right is for one person and one service, and for this direction only. You give
it on the machine that shares the service. It holds at once. You can take it
back, and so can the operator of the relay, who cannot give one. To ask somebody
for a right, see "qrelay request --help".

Every person has a security code. If both of you compare it over another
channel, such as a call, you can be sure whom you deal with. Until then the list
says that the code is not compared; the right holds nevertheless.

These commands need the running client and, except for check, the right to
manage it, see qrelay status.`,
	}
	dial := clientFlag(cmd)
	cmd.AddCommand(newRightListCommand(program, dial), newPeopleCommand(program, dial), newRightGiveCommand(program, dial), newGiveGroupCommand(program, dial),
		newRevokeCommand(program, dial, state.RoleClient), newComparedCommand(program, dial),
		newAssignCommand(program, dial), newUnassignCommand(program, dial),
		newRightCheckCommand(program))
	return cmd
}

func newRightListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the rights this machine gave and those it has",
		Long: `Show the rights this machine gave and those it has.

The direction is "given" or "received". The person is the other side. The
machine is the one that shares the service of a received right; for a given one
it is the only machine that may use it, and empty for all of the person.

"compared" is about the security code of the person. "suspicious" means that
somebody else, or another machine of the person, was known by the name before:
compare the codes before you go on. "unknown" means that the server did not
accept a given right, so nobody can use it. Received rights show only while the
client is connected. "local_users" are those of this machine who may connect with
a received right without managing the client, see "qrelay right assign --help".`,
		RunE: func(c *cobra.Command, _ []string) error {
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			rights, err := control.Rights(c.Context(), running)
			if err != nil {
				return failure(err)
			}
			table := program.Format() == output.FormatTable
			if len(rights.Given)+len(rights.Received) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "This machine gave no right and has none.")
				return err
			}
			rows := output.Collection{Columns: []string{"id", "direction", "service", "person", "person_code", "compared", "machine", "note"}}
			if !table {
				rows.Columns = append(rows.Columns[:7:7], "machine_code", "machine_compared", "suspicious", "unknown", "since", "local_users")
			} else if slices.ContainsFunc(rights.Received, func(r client.Right) bool { return len(r.LocalUsers) > 0 }) {
				rows.Columns = append(rows.Columns, "local_users")
			}
			for _, r := range rights.Given {
				rows.Rows = append(rows.Rows, rightRow(r, "given", table))
			}
			for _, r := range rights.Received {
				rows.Rows = append(rows.Rows, rightRow(r, "received", table))
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

func rightRow(r client.Right, direction string, table bool) output.Row {
	machine := client.Party{}
	if r.Machine != nil {
		machine = *r.Machine
	}
	suspicious := r.Person.Suspicious || machine.Suspicious
	row := output.Row{"id": r.ID, "direction": direction, "service": r.Service, "person": r.Person.Name, "person_code": r.Person.Code,
		"compared": r.Person.Compared, "machine": machine.Name}
	users := []string{}
	for _, u := range r.LocalUsers {
		users = append(users, u.Name)
	}
	if !table {
		row["local_users"] = users
		row["machine_code"], row["machine_compared"] = machine.Code, machine.Compared
		row["suspicious"], row["unknown"], row["since"] = suspicious, r.Unknown, r.Since.Format(time.RFC3339)
		return row
	}
	row["id"], row["local_users"] = shortID(r.ID), strings.Join(users, ", ")
	switch {
	case suspicious:
		row["note"] = "suspicious"
	case r.Unknown:
		row["note"] = "unknown"
	}
	return row
}

// shortID is the beginning of the ID of a right that the commands take too.
func shortID(id string) string { return id[:min(8, len(id))] }

func newRightGiveCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var contactMachine bool
	var r client.GiveRequest
	cmd := &cobra.Command{
		Use:   "give SERVICE PERSON",
		Short: "Let a person reach a service of this machine",
		Long: `Let a person reach a service that this machine shares, from all their machines or
from one of them.

PERSON is the contact text that the other person sends you; "qrelay contact"
shows it there. Somebody you see already, see "qrelay right people", you can also
name by the name or the security code.

  qrelay right give ssh qrelayperson1.AbC...
  qrelay right give web Ada --machine laptop

With --contact-machine only the machine that showed the contact text gets the
right. A machine that its person has not confirmed yet never uses a right.`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			r.Service, r.Person = args[0], args[1]
			r.Only = contactMachine || c.Flags().Changed("machine")
			if c.Flags().Changed("machine") && r.Machine == "" {
				return failure(&core.Error{Code: output.CodeUsage, Message: "--machine needs the name or the security code of a machine",
					NextStep: "Leave it out to give the right to all machines of the person."})
			}
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			right, err := control.GiveRight(c.Context(), running, r)
			if err != nil {
				return failure(err)
			}
			return writeGivenRight(c.OutOrStdout(), program.Format(), right)
		},
	}
	cmd.Flags().StringVar(&r.Machine, "machine", "", "Only for this machine of the person, by name or security code")
	cmd.Flags().BoolVar(&contactMachine, "contact-machine", false, "Only for the machine that showed the contact text")
	cmd.MarkFlagsMutuallyExclusive("machine", "contact-machine")
	return cmd
}

// writeGivenRight tells about a right that was just given.
func writeGivenRight(w io.Writer, format output.Format, right client.Right) error {
	if format != output.FormatTable {
		row := rightRow(right, "given", false)
		var fields []output.Field
		for _, name := range []string{"id", "service", "person", "person_code", "compared", "machine", "machine_code", "suspicious"} {
			fields = append(fields, output.Field{Name: name, Value: row[name]})
		}
		return output.Encode(w, format, output.Object{Fields: fields})
	}
	_, err := fmt.Fprint(w, givenText(right))
	return err
}

func givenText(r client.Right) string {
	who := r.Person.Name
	if who == "" {
		who = "The person"
	}
	if r.Machine != nil {
		who += ", from the machine " + cmp.Or(r.Machine.Name, r.Machine.Code) + " only,"
	}
	text := fmt.Sprintf("%s may reach %s now.\n", who, r.Service)
	if r.Person.Suspicious || r.Machine != nil && r.Machine.Suspicious {
		text += "Careful: somebody else was known by this name before.\n"
	}
	if !r.Person.Compared {
		text += "The security code is not compared. Ask the person for theirs, it has to be this one:\n  " + r.Person.Code +
			"\nIf it is, keep that with: qrelay right compared CODE\n"
	}
	return text
}

// newRevokeCommand returns the command that takes back a right which this machine gave, or at a server any right.
func newRevokeCommand(program *cobracli.Program, dial finder, role state.Role) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "revoke ID",
		Short: "Take back a right that this machine gave",
		Long: `Take back a right that this machine gave. Nobody can connect with it any more,
connections that are open go on. The list shows the ID.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err == nil {
				err = control.RevokeRight(c.Context(), running, args[0])
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "id", Value: args[0]}}})
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), "The right has ended.")
			return err
		},
	}
	if role == state.RoleServer {
		cmd.Short = "End a right between two members"
		cmd.Long = `End a right between two members. Nobody can connect with it any more, connections
that are open go on. The owner of the machine can give a new one. The list of
"qrelay member rights" shows the ID.`
	}
	return cmd
}

func newComparedCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "compared CODE",
		Short: "Keep that you compared a security code",
		Long: `Keep that you compared the security code of a person, or of one of their machines,
over another channel, such as a call.

Take the code from the other person, whose machine shows it with
"qrelay contact", not from the list of this machine.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			p, err := control.Compared(c.Context(), running, args[0])
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "name", Value: p.Name}, {Name: "code", Value: p.Code}, {Name: "compared", Value: p.Compared}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "The code belongs to %s and counts as compared now.\n", cmp.Or(p.Name, p.Code))
			return err
		},
	}
}

func newContactCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "contact",
		Short: "Show the text with which others give you a right",
		Long: `Show your contact text. Send it to somebody who wants to let you reach a service;
they use it with "qrelay right give". It holds no secret and opens nothing, it
only says who you are in this relay.

The code is your security code. Read it out over another channel, such as a
call, so the other person can be sure that the right goes to you.`,
		Args: cobra.NoArgs,
	}
	dial := clientFlag(cmd)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		running, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		rights, err := control.Rights(c.Context(), running)
		if err != nil {
			return failure(err)
		}
		if rights.Contact == "" {
			return failure(&core.Error{Code: output.CodeUnreachable, Message: "this machine is not connected to its relay, or you have not confirmed it yet",
				NextStep: "See its state with: qrelay status"})
		}
		if program.Format() != output.FormatTable {
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "contact", Value: rights.Contact}, {Name: "code", Value: rights.Code}}})
		}
		_, err = fmt.Fprintf(c.OutOrStdout(), "Send this contact text to whoever wants to give you a right:\n\n%s\n\nYour security code:\n\n%s\n", rights.Contact, rights.Code)
		return err
	}
	return cmd
}

func newMemberRightsCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "rights",
		Short: "Show the rights between the members",
		Long: `Show the rights between the members. The person may reach the service on the
machine owner_machine of the owner. The machine is the only one of the person
that may, and empty for all of them.`,
		RunE: func(c *cobra.Command, _ []string) error {
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			rights, err := control.RelayRights(c.Context(), relay)
			if err != nil {
				return failure(err)
			}
			table := program.Format() == output.FormatTable
			if len(rights) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "No member has a right.")
				return err
			}
			rows := output.Collection{Columns: []string{"id", "owner", "owner_machine", "service", "person", "machine", "since"}}
			for _, r := range rights {
				row := output.Row{"id": r.ID, "owner": r.Owner, "owner_machine": r.OwnerMachine, "service": r.Service,
					"person": r.Person, "machine": r.Machine, "since": r.Since.Format(time.RFC3339)}
				if table {
					row["id"], row["since"] = shortID(r.ID), shownTime(r.Since)
				}
				rows.Rows = append(rows.Rows, row)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}
