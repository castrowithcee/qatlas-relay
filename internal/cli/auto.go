package cli

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

const autoLong = `Show or switch the automatic updates of this machine. They are on unless you switch
them off.

qrelay looks for a newer stable release several times a day, at changing times.
It verifies the release like "qrelay update" and installs it once no connection
runs through this machine, then the client and the server start again as the new
release. A connection that is open is never cut; the update waits for its end.

With "off" nothing is installed. qrelay still looks for releases, and "qrelay
status" tells about them. Switch them off to stay on an older release that you
installed by hand.

The system services have no right to change their program. For them the job
` + service.UpdaterName + ` of the system does it with administrator rights, and only an
administrator switches it: call this command as the program of the services.
The client of the signed-in user updates itself. Under Windows one that was not
set up with "qrelay service install client" only tells about a release.`

func newAutoCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auto [on|off]",
		Short: "Show or switch the automatic updates of this machine",
		Long:  autoLong,
		Args: cobra.MatchAll(cobra.MaximumNArgs(1), func(_ *cobra.Command, args []string) error {
			if len(args) == 1 && !slices.Contains([]string{"on", "off"}, args[0]) {
				return failure(&core.Error{Code: output.CodeUsage, Message: "unknown setting \"" + args[0] + "\"", NextStep: "Use on or off."})
			}
			return nil
		}),
		RunE: func(c *cobra.Command, args []string) error {
			host, err := updateHost()
			if err != nil {
				return updateFailure(err)
			}
			updater := update.New(host)
			if len(args) == 1 {
				if err := updater.SetAuto(args[0] == "on"); err != nil {
					return failure(err)
				}
			}
			a, err := updater.Auto()
			if err != nil {
				return err
			}
			if program.Format() == output.FormatTable {
				setting := "on"
				if !a.On {
					setting = "off"
				}
				_, err := fmt.Fprintf(c.OutOrStdout(), "Automatic updates are %s.\n%s", setting, updatesText(a))
				return err
			}
			row := updatesRow(a)
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "auto_update", Value: a.On}, {Name: "mode", Value: string(a.Mode)}, {Name: "update", Value: row["update"]},
				{Name: "update_waiting_since", Value: row["update_waiting_since"]}, {Name: "update_problem", Value: row["update_problem"]}}})
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:    "run",
		Short:  "Update the program of the system services if it is time; the system calls this",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			host, err := updateHost()
			if err != nil {
				return err
			}
			return failure(update.RunJob(c.Context(), host, c.ErrOrStderr()))
		},
	})
	return cmd
}

// updatesRow holds what is known about an update, for the JSON output.
func updatesRow(a update.Auto) output.Row {
	row := output.Row{"auto_update": a.On}
	if a.Available != "" {
		row["update"] = a.Available
	}
	if a.WaitingSince != nil {
		row["update_waiting_since"] = a.WaitingSince.UTC().Format(time.RFC3339)
	}
	if a.Problem != "" {
		row["update_problem"] = a.Problem
	}
	return row
}

// updatesText tells a person about an available release and how it gets installed, or why that does not work.
func updatesText(a update.Auto) string {
	text := ""
	if a.Missing && a.On {
		text = "The job of the system that installs them is not set up. Set it up with the service: qrelay service install client|server --mode system\n"
	}
	if a.Problem != "" {
		text += "The last attempt to update failed: " + a.Problem + "\n"
	}
	byHand := " Install it with: " + a.Command() + "\n"
	switch {
	case a.Available == "":
	case !a.On:
		text += "Release " + a.Available + " is available. Automatic updates are off." + byHand
	case a.WaitingSince != nil:
		text += fmt.Sprintf("Release %s is available. It waits since %s for the end of the connections through this machine.\n"+
			"To install it now, which cuts them: %s\n", a.Available, a.WaitingSince.Local().Format("2006-01-02 15:04"), a.Command())
	case !a.Installs || a.Missing || a.Problem != "":
		text += "Release " + a.Available + " is available." + byHand
	default:
		text += "Release " + a.Available + " is available. It installs itself once no connection runs through this machine.\n"
	}
	return text
}

// addUpdates tells about the updates of the program that a role runs.
func addUpdates(row output.Row, i service.RoleInfo) error {
	if needed, release := update.NeededBy(i.Connection); needed != "" {
		row["update_needed"] = string(needed)
		if release != "" {
			row["needed_release"] = release
		}
	}
	if i.Service == service.NotInstalled {
		return nil
	}
	a, err := update.AutoOf(i.Mode)
	if err != nil {
		return err
	}
	for name, value := range updatesRow(a) {
		row[name] = value
	}
	return nil
}

// writeNeeded puts an update that the server needs in front of everything else.
func writeNeeded(w io.Writer, infos []service.RoleInfo) error {
	for _, i := range infos {
		needed, release := update.NeededBy(i.Connection)
		if needed == "" {
			continue
		}
		text := "UPDATE NEEDED: The server refuses the version of this machine, so it cannot connect."
		if needed == update.NeededSoon {
			text = "UPDATE NEEDED SOON: A coming release of the server will refuse the version of this machine."
		}
		if release != "" {
			text += "\nIt needs release " + release + " or newer."
		}
		if _, err := fmt.Fprintf(w, "\n%s\nUpdate with: %s\n", text, update.Auto{Mode: i.Mode}.Command()); err != nil {
			return err
		}
	}
	return nil
}

// writeAvailable tells once for each program about its update.
func writeAvailable(w io.Writer, infos []service.RoleInfo) error {
	told := map[state.Mode]bool{}
	for _, i := range infos {
		if told[i.Mode] || i.Service == service.NotInstalled {
			continue
		}
		told[i.Mode] = true
		a, err := update.AutoOf(i.Mode)
		if err != nil {
			return err
		}
		if text := updatesText(a); text != "" {
			if _, err := fmt.Fprintf(w, "\n%s", text); err != nil {
				return err
			}
		}
	}
	return nil
}
