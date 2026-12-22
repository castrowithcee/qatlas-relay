package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

// newPeopleCommand returns the command that shows whom a person can choose for a right.
func newPeopleCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "people",
		Short: "Show whom you see in the relay",
		Long: `Show the persons you see in the relay, with the groups you can choose them by:
the operator, whoever a right connects you with, and the members of your groups
that the operator lets see each other. You can give them a right by name. For
anybody else you need the contact text.

The list is empty while the client is not connected.`,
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
			if len(rights.People) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "You see nobody in the relay yet.")
				return err
			}
			rows := output.Collection{Columns: []string{"person", "person_code", "compared", "suspicious", "operator", "groups"}}
			for _, p := range rights.People {
				groups := []string{}
				for _, g := range rights.Groups {
					for _, in := range g.People {
						if in.Code == p.Code {
							groups = append(groups, g.Name)
						}
					}
				}
				row := output.Row{"person": p.Name, "person_code": p.Code, "compared": p.Compared, "suspicious": p.Suspicious,
					"operator": p.Operator, "groups": groups}
				if table {
					row["groups"] = strings.Join(groups, ", ")
				}
				rows.Rows = append(rows.Rows, row)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

func newGiveGroupCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "give-group SERVICE GROUP",
		Short: "Let each person in a group reach a service of this machine",
		Long: `Let each person who is in a group now reach a service that this machine shares,
from all their machines. "qrelay right people" shows the groups you can choose.

Every person gets a right of their own, which you can take back alone. The group
itself gets none: whoever joins it later cannot reach the service, and whoever
leaves it keeps the right until you take it back. The command shows the persons
and asks before it gives anything. You yourself are left out.`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			rights, err := control.Rights(c.Context(), running)
			if err != nil {
				return failure(err)
			}
			group, err := rights.Group(args[1])
			if err != nil {
				return failure(err)
			}
			return gate.Run(cobracli.Request{Question: groupQuestion(args[0], group)}, func() error {
				given, failed := control.GiveRights(c.Context(), running, args[0], group.People)
				if failed != nil && len(given) == 0 {
					return failure(failed)
				}
				if err := showGiven(c, program, args[0], given); err != nil || failed == nil {
					return err
				}
				return failure(&core.Error{Code: output.CodeRuntime,
					Message:  fmt.Sprintf("%d of %d persons got no right: %v", len(group.People)-len(given), len(group.People), failed),
					NextStep: "See who has one with: qrelay right list"})
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func groupQuestion(service string, g client.Group) string {
	var b strings.Builder
	for _, p := range g.People {
		fmt.Fprintf(&b, "  %s  %s  %s\n", p.Name, p.Code, codeNote(p.Compared, p.Suspicious))
	}
	return fmt.Sprintf("These persons are in the group %s now:\n\n%s\nGive each of them the right to reach %s?", g.Name, b.String(), service)
}

// codeNote says whether the security code of a party was compared.
func codeNote(compared, suspicious bool) string {
	switch {
	case suspicious:
		return "careful: somebody else was known by this name before"
	case compared:
		return "code compared"
	}
	return "code not compared"
}

func showGiven(c *cobra.Command, program *cobracli.Program, service string, given []client.Right) error {
	if program.Format() == output.FormatTable {
		var names []string
		for _, r := range given {
			names = append(names, r.Person.Name)
		}
		_, err := fmt.Fprintf(c.OutOrStdout(), "%s may reach %s now, each with a right of their own.\n", strings.Join(names, ", "), service)
		return err
	}
	rows := output.Collection{Columns: []string{"id", "service", "person", "person_code", "compared", "suspicious"}}
	for _, r := range given {
		rows.Rows = append(rows.Rows, output.Row{"id": r.ID, "service": r.Service, "person": r.Person.Name, "person_code": r.Person.Code,
			"compared": r.Person.Compared, "suspicious": r.Person.Suspicious})
	}
	return output.Encode(c.OutOrStdout(), program.Format(), rows)
}
