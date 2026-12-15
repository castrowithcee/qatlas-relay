package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

func newAssignCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "assign ID USER",
		Short: "Let a user of this machine connect with a right of it",
		Long: `Let a user of this machine connect with a right that this machine has, through the
client that runs as a service of the system. Nobody is assigned at first; those
who manage the client need no assignment.

ID is the one of a received right in "qrelay right list". The assignment is for
this right and this user alone, and ends with the right.

The user also has to be in the group ` + control.UsersGroup + `. An administrator adds them once;
the command is shown as long as it is needed. The group alone opens nothing.`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			u, err := control.Assign(c.Context(), running, control.Assignment{Right: args[0], User: args[1]})
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "id", Value: args[0]},
					{Name: "user", Value: u.Name}, {Name: "user_id", Value: u.ID}, {Name: "join_command", Value: u.Join}, {Name: "sign_in_again", Value: u.Join != ""}}})
			}
			text := fmt.Sprintf("%s may connect with this right now.\n", u.Name)
			if u.Join != "" {
				text = fmt.Sprintf("The right is assigned to %s, who is not in the group for it yet. Run this once:\n\n  %s\n\nThen %s has to sign in again.\n", u.Name, u.Join, u.Name)
			}
			_, err = fmt.Fprint(c.OutOrStdout(), text)
			return err
		},
	}
}

func newUnassignCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "unassign ID USER",
		Short: "Stop letting a user of this machine connect with a right",
		Long: `Stop letting a user of this machine connect with a right. The next connection is
refused, those that are open go on.`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err == nil {
				err = control.Unassign(c.Context(), running, control.Assignment{Right: args[0], User: args[1]})
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "id", Value: args[0]}, {Name: "user", Value: args[1]}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "%s cannot connect with this right any more.\n", args[1])
			return err
		},
	}
}
