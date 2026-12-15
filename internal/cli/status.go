package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

func newStatusCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the roles set up on this machine",
		Long: `Show the roles set up on this machine, with the version of their state format.

The mode "user" runs for the signed-in user, the mode "system" as a service of
the system; the column service then says what that service does. The state of a
service is readable for its own user and the administrator only; for anyone
else the column error says so.

The column manage says, under Linux, whether you may manage the client service.
Root may, and every member of the group ` + control.Group + `. Join it and sign in again:

  ` + control.JoinCommand,
		RunE: func(c *cobra.Command, _ []string) error {
			infos, err := service.Status(c.Context())
			if err != nil {
				return err
			}
			if len(infos) == 0 && program.Format() == output.FormatTable {
				_, err := fmt.Fprintln(c.OutOrStdout(), "No role is set up on this machine.")
				return err
			}
			list := output.Collection{Columns: []string{"role", "mode", "service", "manage", "format", "database", "error"}}
			for _, i := range infos {
				row := output.Row{"role": string(i.Role), "mode": string(i.Mode)}
				if i.Database != "" {
					row["database"] = i.Database
				}
				if i.Err != nil {
					row["error"] = i.Err.Error()
				} else if i.Database != "" {
					row["format"] = int64(i.Format)
				}
				if i.Service != "" {
					row["service"] = string(i.Service)
				}
				if i.Access != "" {
					row["manage"] = i.Access == service.Manage
				}
				list.Rows = append(list.Rows, row)
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), list); err != nil || program.Format() != output.FormatTable {
				return err
			}
			return writeRefusals(c.OutOrStdout(), infos)
		},
	}
}

// writeRefusals tells a person what to do where the client service refused them.
func writeRefusals(w io.Writer, infos []service.RoleInfo) error {
	for _, i := range infos {
		var e *core.Error
		if i.Access == service.Denied && errors.As(i.Err, &e) {
			if _, err := fmt.Fprintf(w, "\nYou may not manage the client service. %s\n", e.NextStep); err != nil {
				return err
			}
		}
	}
	return nil
}
