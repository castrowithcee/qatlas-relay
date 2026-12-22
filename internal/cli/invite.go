package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func newInviteCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "invite",
		Short: "Invite people to the relay this machine serves",
		Long: `Invite people to the relay this machine serves, and more machines of people who
belong to it.

An invitation is a command to send to the person. It installs qrelay for the
user who runs it, without administrator rights, where it is missing, and joins.
It works once. Whoever runs it first gets in, so send it on a way that only the
person reads.

These commands need the running server and the right to manage it: root has it,
and every member of the group ` + control.ServerGroup + `. Join it and sign in again:

  ` + control.ServerJoinCommand,
	}
	dial := serverFlag(cmd)
	cmd.AddCommand(newInviteAddCommand(program, dial), newInviteListCommand(program, dial), newInviteRemoveCommand(program, dial))
	return cmd
}

// serverFlag adds the choice between two servers to cmd and returns the way to the chosen one.
func serverFlag(cmd *cobra.Command) finder {
	return modeFlag(cmd, "server", service.DialManagedServer, service.DialServer)
}

func newInviteAddCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var r server.Request
	cmd := &cobra.Command{
		Use:   "add PERSON",
		Short: "Invite a new person, or another machine of a member",
		Long: `Invite a new person under a name that you choose, or with --another-machine
another machine of a member.

Another machine uses the rights of the person only after the person has
confirmed it on one of their machines. So nobody can pass a machine off as
somebody else's.

A new person can be asked for access with the invitation: --ask names a service,
and --for and --reason belong to the --ask before them. Without --for the right
is for the operator, see "qrelay member operator". The requests open when the
person joins, and nothing is shared until the person confirms them. The
invitation itself does not mention them.

  qrelay invite add Ada
  qrelay invite add Ada --ask ssh --reason "to fix the backup" --ask web --for Bob
  qrelay invite add Ada --another-machine
  qrelay invite add "Bob Example" --valid 72h`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			r.Person = args[0]
			if r.Validity == 0 {
				return failure(&core.Error{Code: output.CodeUsage, Message: "an invitation needs some time", NextStep: "Use a time such as 48h."})
			}
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			i, err := control.Invite(c.Context(), relay, r)
			if err != nil {
				return failure(err)
			}
			return writeInvited(c.OutOrStdout(), program.Format(), i)
		},
	}
	cmd.Flags().BoolVar(&r.Another, "another-machine", false, "Invite another machine of a member")
	cmd.Flags().DurationVar(&r.Validity, "valid", server.DefaultValidity, "How long the invitation works, at most 720h")
	addRequestFlags(cmd, &r.Requests)
	return cmd
}

// writeInvited shows the commands of a new invitation and to the operator what goes with it.
func writeInvited(w io.Writer, format output.Format, i server.Invited) error {
	if format != output.FormatTable {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "id", Value: i.ID}, {Name: "person", Value: i.Person}, {Name: "another_machine", Value: i.Another},
			{Name: "expires", Value: i.Expires.Format(time.RFC3339)}, {Name: "shell", Value: i.Shell}, {Name: "powershell", Value: i.PowerShell},
			{Name: "requests", Value: nested(format, invitationRows(i.Requests), invitationRequests(i.Requests))}}})
	}
	_, err := fmt.Fprintf(w, `Send one of these commands to %s. It works once, until %s.

Linux, macOS and WSL:

%s

Windows, in PowerShell:

%s
`, i.Person, shownTime(i.Expires), i.Shell, i.PowerShell)
	if err == nil && len(i.Requests) > 0 {
		_, err = fmt.Fprintf(w, "\nAfter joining, %s is asked for: %s\n", i.Person, invitationRequests(i.Requests))
	}
	return err
}

func shownTime(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

func newInviteListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the open invitations",
		Long: `Show the open invitations and the requests for access that go with them. Their
commands are shown only once, when they are made.`,
		RunE: func(c *cobra.Command, _ []string) error {
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			items, err := control.Invitations(c.Context(), relay)
			if err != nil {
				return failure(err)
			}
			table := program.Format() == output.FormatTable
			if len(items) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "No invitation is open.")
				return err
			}
			rows := output.Collection{Columns: []string{"id", "person", "another_machine", "expires", "requests"}}
			for _, i := range items {
				expires := i.Expires.Format(time.RFC3339)
				if table {
					expires = shownTime(i.Expires)
				}
				rows.Rows = append(rows.Rows, output.Row{"id": i.ID, "person": i.Person, "another_machine": i.Another, "expires": expires,
					"requests": nested(program.Format(), invitationRows(i.Requests), invitationRequests(i.Requests))})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

func newInviteRemoveCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "remove ID",
		Short: "Withdraw an open invitation",
		Long:  "Withdraw an open invitation. Nobody can join with it any more.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return failure(&core.Error{Code: output.CodeUsage, Message: "this is no number of an invitation",
					NextStep: "See the open invitations with: qrelay invite list"})
			}
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			if err := control.Withdraw(c.Context(), relay, id); err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "id", Value: id}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "The invitation %d is withdrawn.\n", id)
			return err
		},
	}
}

func newMemberCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "member",
		Short: "See and remove the members of the relay this machine serves, and their rights",
		Long: `See the members of the relay this machine serves. A member is a person with all
their machines. "qrelay invite" lets new ones in, and "remove" puts one out.

A right lets a member reach a service on a machine of another one. Only the
owner of the machine gives it, here you see all of them and can end each.

These commands need the running server and the right to manage it, see
"qrelay invite --help".`,
	}
	dial := serverFlag(cmd)
	cmd.AddCommand(newMemberListCommand(program, dial), newMemberRemoveCommand(program, dial), newMemberRightsCommand(program, dial), newMemberLimitCommand(program, dial), newOperatorCommand(program, dial), newRevokeCommand(program, dial, state.RoleServer))
	return cmd
}

func newMemberListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the members and their machines",
		Long: `Show the members with one line for each machine. The codes are the security codes
of the person and of the machine, which people compare over another channel. A
waiting machine was not confirmed by the person yet. The operator is the person
that "qrelay member operator" named. Speed and connections are the limits that
hold for the person, see "qrelay member limit".`,
		RunE: func(c *cobra.Command, _ []string) error {
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			members, err := control.Members(c.Context(), relay)
			if err != nil {
				return failure(err)
			}
			if len(members) == 0 && program.Format() == output.FormatTable {
				_, err := fmt.Fprintln(c.OutOrStdout(), "The relay has no members yet. Invite one with: qrelay invite add PERSON")
				return err
			}
			table := program.Format() == output.FormatTable
			rows := output.Collection{Columns: []string{"person", "machine", "online", "waiting", "operator", "speed", "connections", "machine_code", "person_code"}}
			for _, p := range members {
				for _, m := range p.Machines {
					row := output.Row{"person": p.Person, "machine": m.Name, "online": m.Online,
						"waiting": m.Waiting, "operator": p.Operator, "machine_code": m.Code, "person_code": p.Code}
					putLimits(row, p.Limits, table)
					rows.Rows = append(rows.Rows, row)
				}
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

// finder returns the way to the running role that a command is for.
type finder func(context.Context) (control.Dialer, error)

// modeFlag adds the choice between two running roles to cmd. Without it managed finds the only one.
func modeFlag(cmd *cobra.Command, role string, managed finder, of func(state.Mode) control.Dialer) finder {
	var name string
	cmd.PersistentFlags().StringVar(&name, "mode", "", "which "+role+" where two run: user or system")
	return func(ctx context.Context) (control.Dialer, error) {
		if name == "" {
			return managed(ctx)
		}
		mode, err := service.ParseMode(name)
		return of(mode), err
	}
}
