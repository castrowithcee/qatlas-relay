package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

func newGroupCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "group",
		Short: "Sort the members of the relay this machine serves into groups",
		Long: `Sort the members of the relay this machine serves into groups, such as customers,
family or friends.

A member sees only the operator and whoever a right connects them with. In a
visible group the members see each other too. "qrelay member operator" says who
the operator is.

A group opens nothing. Members who see it can choose it to give each person in
it a right at once; whoever joins the group later has none, and whoever leaves
it keeps theirs.

These commands need the running server and the right to manage it, see
"qrelay invite --help".`,
	}
	dial := serverFlag(cmd)
	cmd.AddCommand(newGroupListCommand(program, dial), newGroupAddCommand(program, dial), newGroupRenameCommand(program, dial),
		newGroupVisibleCommand(program, dial), newGroupPeopleCommand(program, dial, true), newGroupPeopleCommand(program, dial, false),
		newGroupRemoveCommand(program, dial))
	return cmd
}

func groupRow(g server.Group, table bool) output.Row {
	row := output.Row{"name": g.Name, "visible": g.Visible, "people": g.People}
	if table {
		row["people"] = strings.Join(g.People, ", ")
	}
	return row
}

func newGroupListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the groups and the persons in them",
		Long: `Show the groups and the persons in them. In a visible group the persons see each
other.`,
		RunE: func(c *cobra.Command, _ []string) error {
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			groups, err := control.Groups(c.Context(), relay)
			if err != nil {
				return failure(err)
			}
			table := program.Format() == output.FormatTable
			if len(groups) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "There is no group. Make one with: qrelay group add GROUP")
				return err
			}
			rows := output.Collection{Columns: []string{"name", "visible", "people"}}
			for _, g := range groups {
				rows.Rows = append(rows.Rows, groupRow(g, table))
			}
			return output.Encode(c.OutOrStdout(), program.Format(), rows)
		},
	}
}

// changeGroup lets do change a group of the relay that dial finds and shows the group after that.
func changeGroup(c *cobra.Command, program *cobracli.Program, dial finder, do func(context.Context, control.Dialer) (server.Group, error)) error {
	relay, err := dial(c.Context())
	if err != nil {
		return failure(err)
	}
	g, err := do(c.Context(), relay)
	if err != nil {
		return failure(err)
	}
	if program.Format() != output.FormatTable {
		row := groupRow(g, false)
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
			{Name: "name", Value: row["name"]}, {Name: "visible", Value: row["visible"]}, {Name: "people", Value: row["people"]}}})
	}
	people, sight := "nobody", "do not see each other"
	if len(g.People) > 0 {
		people = strings.Join(g.People, ", ")
	}
	if g.Visible {
		sight = "see each other"
	}
	_, err = fmt.Fprintf(c.OutOrStdout(), "In the group %s: %s. The persons in it %s.\n", g.Name, people, sight)
	return err
}

func newGroupAddCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var g server.Group
	cmd := &cobra.Command{
		Use:   "add GROUP [PERSON...]",
		Short: "Make a group",
		Long: `Make a group, with the named members in it. They do not see each other unless
--visible says so.

  qrelay group add Customers "Bob Example" Eve
  qrelay group add Family Ada Bob --visible`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			g.Name, g.People = args[0], args[1:]
			return changeGroup(c, program, dial, func(ctx context.Context, relay control.Dialer) (server.Group, error) {
				return control.AddGroup(ctx, relay, g)
			})
		},
	}
	cmd.Flags().BoolVar(&g.Visible, "visible", false, "Let the persons in the group see each other")
	return cmd
}

func newGroupRenameCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "rename GROUP NAME",
		Short: "Give a group another name",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if strings.TrimSpace(args[1]) == "" {
				return failure(&core.Error{Code: output.CodeUsage, Message: "a group needs a name", NextStep: "Name it after the group."})
			}
			return changeGroup(c, program, dial, func(ctx context.Context, relay control.Dialer) (server.Group, error) {
				return control.ChangeGroup(ctx, relay, server.GroupChange{Group: args[0], Name: args[1]})
			})
		},
	}
}

func newGroupVisibleCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "visible GROUP on|off",
		Short: "Choose whether the persons in a group see each other",
		Long: `Choose whether the persons in a group see each other. With "on" each of them
learns the names and the security codes of the others and the name of the group.
Their machines stay hidden.`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			visible := args[1] == "on"
			if !visible && args[1] != "off" {
				return failure(&core.Error{Code: output.CodeUsage, Message: fmt.Sprintf("%q is neither on nor off", args[1]), NextStep: "Use on or off."})
			}
			return changeGroup(c, program, dial, func(ctx context.Context, relay control.Dialer) (server.Group, error) {
				return control.ChangeGroup(ctx, relay, server.GroupChange{Group: args[0], Visible: &visible})
			})
		},
	}
}

// newGroupPeopleCommand returns the command that puts members into a group or takes them out.
func newGroupPeopleCommand(program *cobracli.Program, dial finder, in bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "put GROUP PERSON...",
		Short: "Put members into a group",
		Long: `Put members into a group. They get no right with it, not even where others in the
group have one.`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			change := server.GroupChange{Group: args[0], Remove: args[1:]}
			if in {
				change.Add, change.Remove = change.Remove, nil
			}
			return changeGroup(c, program, dial, func(ctx context.Context, relay control.Dialer) (server.Group, error) {
				return control.ChangeGroup(ctx, relay, change)
			})
		},
	}
	if !in {
		cmd.Use, cmd.Short, cmd.Long = "take GROUP PERSON...", "Take members out of a group", "Take members out of a group. They keep their rights and stay members of the relay."
	}
	return cmd
}

func newGroupRemoveCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "remove GROUP",
		Short: "Remove a group",
		Long:  "Remove a group. The persons in it stay members and keep their rights.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			relay, err := dial(c.Context())
			if err == nil {
				err = control.RemoveGroup(c.Context(), relay, args[0])
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "name", Value: args[0]}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "The group %s is gone.\n", args[0])
			return err
		},
	}
}

func newOperatorCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var none bool
	cmd := &cobra.Command{
		Use:   "operator [PERSON]",
		Short: "Say which member runs the relay",
		Long: `Say which member runs the relay. Every member sees this person and can give them
a right, and this person sees every member and every group on their own machines.
They need no right to manage the server, and get none here.

With --none nobody is.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			person := strings.TrimSpace(strings.Join(args, ""))
			if none == (person != "") {
				return failure(&core.Error{Code: output.CodeUsage, Message: "name one member, or nobody with --none",
					NextStep: "See the members with: qrelay member list"})
			}
			relay, err := dial(c.Context())
			if err == nil {
				err = control.SetOperator(c.Context(), relay, person)
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "operator", Value: person}}})
			}
			text := "No member counts as the operator now.\n"
			if person != "" {
				text = person + " counts as the operator now. Every member sees this person, who sees everybody.\n"
			}
			_, err = fmt.Fprint(c.OutOrStdout(), text)
			return err
		},
	}
	cmd.Flags().BoolVar(&none, "none", false, "No member runs the relay")
	return cmd
}
