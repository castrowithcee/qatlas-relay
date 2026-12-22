package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// putLimits adds the limits that hold to a row.
func putLimits(row output.Row, l server.Limits, table bool) {
	row["speed"], row["connections"] = l.Speed, l.Connections
	if table {
		row["speed"], row["connections"] = server.ShownSpeed(l.Speed), server.ShownConnections(l.Connections)
	}
}

// ownValue is nil for a limit that follows the default.
func ownValue(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func newMemberLimitCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var speed, connections string
	cmd := &cobra.Command{
		Use:   "limit [PERSON]",
		Short: "See and set the speed and the number of connections of members",
		Long: `See and set how fast and how many connections to services at the same time a
member may use, each on all their machines together. A connection counts for the
person who opens it, in both directions. Without a setting nothing is limited.

Without --speed and --connections the command shows what holds. With them it
sets the default for every member, or with PERSON what differs for this person:

  qrelay member limit --speed 2MiB --connections 10
  qrelay member limit Ada --speed none
  qrelay member limit Ada --speed default --connections 3

A speed is a number with B, KiB, MiB or GiB, per second, at least 1KiB. "none"
lifts a limit, "default" returns a person to the default. A new speed holds for
running connections too. A smaller number of connections ends none of them, it
only turns new ones away. Direct connections between two machines do not run
through the server, so no limit holds for them.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			person := ""
			if len(args) > 0 {
				person = args[0]
			}
			set := c.Flags().Changed("speed") || c.Flags().Changed("connections")
			change, err := server.ParseLimitChange(person, speed, connections)
			if err != nil {
				return failure(err)
			}
			relay, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			if !set {
				return showLimits(c, program, relay, change.Person)
			}
			done, err := control.SetLimits(c.Context(), relay, change)
			if err != nil {
				return failure(err)
			}
			return showLimited(c, program, done)
		},
	}
	cmd.Flags().StringVar(&speed, "speed", "", `Top speed, such as 500KiB or 2MiB per second, "none" or "default"`)
	cmd.Flags().StringVar(&connections, "connections", "", `Connections at the same time, "none" or "default"`)
	return cmd
}

// showLimited shows what holds after a change.
func showLimited(c *cobra.Command, program *cobracli.Program, done server.Limited) error {
	if program.Format() != output.FormatTable {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
			{Name: "person", Value: done.Person}, {Name: "speed", Value: done.Limits.Speed}, {Name: "connections", Value: done.Limits.Connections},
			{Name: "own_speed", Value: ownValue(done.Own.Speed)}, {Name: "own_connections", Value: ownValue(done.Own.Connections)}}})
	}
	who := done.Person
	if who == "" {
		who = "a member without limits of their own"
	}
	_, err := fmt.Fprintf(c.OutOrStdout(), "For %s now: speed %s, connections %s.\n", who,
		server.ShownSpeed(done.Limits.Speed), server.ShownConnections(done.Limits.Connections))
	return err
}

// showLimits shows the default and what holds for each member, or for person alone.
func showLimits(c *cobra.Command, program *cobracli.Program, relay control.Dialer, person string) error {
	everybody, err := control.DefaultLimits(c.Context(), relay)
	if err != nil {
		return failure(err)
	}
	members, err := control.Members(c.Context(), relay)
	if err != nil {
		return failure(err)
	}
	table := program.Format() == output.FormatTable
	rows := output.Collection{Columns: []string{"person", "speed", "connections", "own_speed", "own_connections", "person_code"}}
	add := func(name, code string, holds server.Limits, own server.OwnLimits) {
		row := output.Row{"person": name, "person_code": code, "own_speed": ownValue(own.Speed), "own_connections": ownValue(own.Connections)}
		putLimits(row, holds, table)
		if table {
			row["own_speed"], row["own_connections"] = yes(own.Speed != nil), yes(own.Connections != nil)
		}
		rows.Rows = append(rows.Rows, row)
	}
	if person == "" {
		name := ""
		if table {
			name = "(default)"
		}
		add(name, "", everybody, server.OwnLimits{})
	}
	for _, p := range members {
		if person == "" || p.Person == person {
			add(p.Person, p.Code, p.Limits, p.Own)
		}
	}
	if person != "" && len(rows.Rows) == 0 {
		return failure(&core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no member has the name %q", person),
			NextStep: "See the members with: qrelay member list"})
	}
	return output.Encode(c.OutOrStdout(), program.Format(), rows)
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
