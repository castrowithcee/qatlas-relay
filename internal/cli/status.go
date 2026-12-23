package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

const statusLong = `Show the roles set up on this machine, with the version of their state format.

The mode "user" runs for the signed-in user, the mode "system" as a service of
the system. The column service says whether it runs, the column start what starts
it: "sign-in" of its user, "boot" of the machine, which under Linux also a
client of a user with lingering does, or "manual". The state of a
service of the system is readable for its own user and the administrator only; for anyone
else the column error says so.

The column manage says whether you may manage the service. Root may, under Windows
administrators, and for the client every member of the group ` + control.Group + `, under
macOS and Windows ` + control.AdminsGroup + `, for the server of ` + control.ServerGroup + `.
Where you may not, the output names the command that joins the group. Under Linux:

  ` + control.JoinCommand + `
  ` + control.ServerJoinCommand + `

For a running client it also tells whether the client is connected to its
relay, why not, and which release is needed when the versions do not fit. The
JSON output has this in the columns connection, relay, problem and
needed_release. The column update_needed says "now" when the server refuses the
version of this machine, and "soon" when a coming release of the server will.

The columns person and code name the member this machine belongs to and its
security code. The column unconfirmed says that this machine waits until the
person confirms it on another one, and waiting_machines counts those that wait
for your confirmation, see "qrelay help machine". The column waiting_requests
counts the requests for access that wait for your answer, see "qrelay request".

It also tells about an update that is available: in JSON in the columns update,
auto_update, update_waiting_since, while streams run through this machine, and
update_problem. "qrelay update auto" switches the automatic updates.

While the server of a relay keeps a history of connections, the client says so:
who connected which machine to which service, when and how much data, kept for
the number of days named. In JSON this is in the columns history and
history_days. It is the word of the server, which a member cannot check, and it
is known while the client is connected. For a server these columns say whether
its history is on, and history_problem why it is incomplete.

For a server it tells how the clients reach it, in JSON in the columns domain,
port_443, proxy and listen. port_443 is relay or proxy.`

func newStatusCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the roles set up on this machine",
		Long:  statusLong,
		RunE: func(c *cobra.Command, _ []string) error {
			infos, err := service.Status(c.Context())
			if err != nil {
				return err
			}
			if len(infos) == 0 && program.Format() == output.FormatTable {
				_, err := fmt.Fprintln(c.OutOrStdout(), "No role is set up on this machine.")
				return err
			}
			list := output.Collection{Columns: []string{"role", "mode", "service", "start", "manage", "format", "database", "error"}}
			if program.Format() != output.FormatTable {
				list.Columns = append(list.Columns, "connection", "relay", "problem", "needed_release",
					"person", "code", "unconfirmed", "waiting_machines", "waiting_requests",
					"history", "history_days", "history_problem",
					"update_needed", "update", "auto_update", "update_waiting_since", "update_problem",
					"domain", "port_443", "proxy", "listen")
			}
			for _, i := range infos {
				row := statusRow(i)
				if program.Format() != output.FormatTable {
					addConnection(row, i.Connection)
					addServer(row, i.Server)
					addHistory(row, i)
					if err := addUpdates(row, i); err != nil {
						return err
					}
				}
				list.Rows = append(list.Rows, row)
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), list); err != nil || program.Format() != output.FormatTable {
				return err
			}
			if err := writeNeeded(c.OutOrStdout(), infos); err != nil {
				return err
			}
			if err := writeRefusals(c.OutOrStdout(), infos); err != nil {
				return err
			}
			if err := writeConnections(c.OutOrStdout(), infos); err != nil {
				return err
			}
			if err := writeServers(c.OutOrStdout(), infos); err != nil {
				return err
			}
			return writeAvailable(c.OutOrStdout(), infos)
		},
	}
}

func statusRow(i service.RoleInfo) output.Row {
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
	if i.Start != "" {
		row["start"] = string(i.Start)
	}
	if i.Access != "" {
		row["manage"] = i.Access == service.Manage
	}
	return row
}

// writeRefusals tells a person what to do where a service refused them.
func writeRefusals(w io.Writer, infos []service.RoleInfo) error {
	for _, i := range infos {
		var e *core.Error
		if i.Access == service.Denied && errors.As(i.Err, &e) {
			if _, err := fmt.Fprintf(w, "\nYou may not manage the %s service. %s\n", i.Role, e.NextStep); err != nil {
				return err
			}
		}
	}
	return nil
}

func addConnection(row output.Row, s *client.Status) {
	if s == nil {
		return
	}
	row["connection"] = string(s.Phase)
	if s.Address != "" {
		row["relay"] = s.Address
	}
	if s.Person != "" {
		row["person"], row["code"], row["unconfirmed"], row["waiting_machines"] = s.Person, s.Code, s.Unconfirmed, int64(waitingMachines(s))
		row["waiting_requests"] = int64(s.WaitingRequests)
	}
	if s.Problem != nil {
		row["problem"] = string(s.Problem.Reason)
		if s.Problem.Release != "" {
			row["needed_release"] = s.Problem.Release
		}
	}
}

func waitingRequestsText(n int) string {
	if n == 1 {
		return "1 request for access waits for your answer. See it with: qrelay request list"
	}
	return fmt.Sprintf("%d requests for access wait for your answer. See them with: qrelay request list", n)
}

// waitingMachines counts the machines that wait for the confirmation of the person.
func waitingMachines(s *client.Status) int {
	n := 0
	for _, m := range s.Machines {
		if m.Waiting {
			n++
		}
	}
	return n
}

// writeConnections tells a person about the connection of each running client.
func writeConnections(w io.Writer, infos []service.RoleInfo) error {
	for _, i := range infos {
		s := i.Connection
		if s == nil {
			continue
		}
		text := "This client belongs to no relay yet. Join one with the command of an invitation."
		switch s.Phase {
		case client.Connected:
			text = fmt.Sprintf("The client is connected to %s at %s.", s.Relay, s.Address)
		case client.Connecting:
			text = fmt.Sprintf("The client is connecting to %s.", s.Address)
		case client.Waiting, client.Removed:
			text = fmt.Sprintf("The client is not connected to %s.", s.Address)
		}
		if s.Unconfirmed {
			text += "\n" + unconfirmedText(s.Code)
		}
		if waitingMachines(s) > 0 {
			text += "\nA machine waits for your confirmation. See it with: qrelay machine list"
		}
		if n := s.WaitingRequests; n > 0 {
			text += "\n" + waitingRequestsText(n)
		}
		if s.HistoryDays > 0 {
			text += "\nThe server keeps a history of connections: who connected to which service, when and how much data.\n" +
				"It keeps each entry for " + days(int(s.HistoryDays)) + "."
		}
		if s.Problem != nil {
			text += "\n" + s.Problem.String()
		}
		if s.Retry != nil {
			text += "\nIt tries again at " + s.Retry.Local().Format("15:04:05") + "."
		}
		if _, err := fmt.Fprintf(w, "\n%s\n", text); err != nil {
			return err
		}
	}
	return nil
}

func addServer(row output.Row, s *server.Config) {
	if s == nil {
		return
	}
	row["listen"] = s.Listen
	if s.Domain != "" {
		row["domain"] = s.Domain
	}
	switch {
	case s.Direct:
		row["port_443"] = port443("")
	case s.Route != nil:
		row["proxy"], row["port_443"] = string(s.Route.Kind), port443(string(s.Route.Kind))
	}
}

func addHistory(row output.Row, i service.RoleInfo) {
	if s := i.Connection; s != nil && s.Phase == client.Connected {
		row["history"] = s.HistoryDays > 0
		if s.HistoryDays > 0 {
			row["history_days"] = int64(s.HistoryDays)
		}
	}
	if h := i.History; h != nil {
		row["history"], row["history_days"] = h.Enabled, int64(h.Days)
		if h.Problem != "" {
			row["history_problem"] = h.Problem
		}
	}
}

// historyNote is what a person reads about the history of a server, or empty.
func historyNote(h *server.HistoryState) string {
	if h == nil {
		return ""
	}
	var text string
	if h.Enabled {
		text = "\nThe server keeps a history of connections for " + days(h.Days) + "."
	}
	if h.Problem != "" {
		text += "\nThe history is incomplete: " + h.Problem
	}
	return text
}

// writeServers tells a person how each server is reached.
func writeServers(w io.Writer, infos []service.RoleInfo) error {
	for _, i := range infos {
		if i.Server == nil {
			continue
		}
		text := "The server has no domain yet. Set it up with: sudo qrelay server setup <domain>"
		if s := i.Server; s.Domain != "" && s.Direct {
			text = fmt.Sprintf("Clients reach the server at https://%s. It has port 443 to itself.", s.Domain)
		} else if s.Domain != "" && s.Route != nil {
			text = fmt.Sprintf("Clients reach the server at https://%s through %s. It listens on %s.", s.Domain, s.Route.Kind, s.Listen)
		}
		text += historyNote(i.History)
		if _, err := fmt.Fprintf(w, "\n%s\n", text); err != nil {
			return err
		}
	}
	return nil
}
