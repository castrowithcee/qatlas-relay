package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

func newServerConnectionsCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connections",
		Short: "Show the connected machines and the running connections",
		Long: `Show which machines are connected to the server of this machine, and which
connections to services run through it now: from whom to whom, since when, and
how much data each direction carried. "sent" goes to the service and "received"
comes from it. The server counts the encrypted bytes and sees nothing of what
they say. Nothing of this is stored.

In JSON and the other formats for programs each row is a machine or a
connection, told apart by the column type. A connection starts at person and
machine and ends at to_person and to_machine; the bytes are in sent_bytes and
received_bytes, and the current rate in bytes per second in sent_rate and
received_rate.

The command needs the running server and the right to manage it, see
"qrelay invite --help".`,
		Args: cobra.NoArgs,
	}
	dial := serverFlag(cmd)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		live, err := control.Live(c.Context(), relay)
		if err != nil {
			return failure(err)
		}
		if program.Format() == output.FormatTable {
			return showLive(c.OutOrStdout(), live)
		}
		return output.Encode(c.OutOrStdout(), program.Format(), liveRows(live))
	}
	return cmd
}

// showLive writes the machines and the connections as two tables for a person.
func showLive(w io.Writer, live server.Live) error {
	if len(live.Machines) == 0 && len(live.Connections) == 0 {
		_, err := fmt.Fprintln(w, "No machine is connected.")
		return err
	}
	machines := output.Collection{Columns: []string{"person", "machine", "since"}}
	for _, m := range live.Machines {
		machines.Rows = append(machines.Rows, output.Row{"person": m.Person, "machine": m.Machine, "since": shownTime(m.Since)})
	}
	if err := output.Encode(w, output.FormatTable, machines); err != nil {
		return err
	}
	if len(live.Connections) == 0 {
		_, err := fmt.Fprintln(w, "\nNo connection to a service runs.")
		return err
	}
	connections := output.Collection{Columns: []string{"from", "to", "service", "since", "sent", "received", "sending", "receiving"}}
	for _, c := range live.Connections {
		connections.Rows = append(connections.Rows, output.Row{"from": c.From.Person + "/" + c.From.Machine,
			"to": c.To.Person + "/" + c.To.Machine, "service": c.Service, "since": shownTime(c.Since),
			"sent": shownBytes(c.SentBytes), "received": shownBytes(c.ReceivedBytes),
			"sending": shownBytes(c.SentRate) + "/s", "receiving": shownBytes(c.ReceivedRate) + "/s"})
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	return output.Encode(w, output.FormatTable, connections)
}

func shownBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value, unit := float64(n)/1024, 0
	for ; value >= 1024 && unit < 3; unit++ {
		value /= 1024
	}
	return fmt.Sprintf("%.1f %s", value, []string{"KiB", "MiB", "GiB", "TiB"}[unit])
}

func liveRows(live server.Live) output.Collection {
	rows := output.Collection{Columns: []string{"type", "person", "person_code", "machine", "machine_code", "since", "service",
		"to_person", "to_person_code", "to_machine", "to_machine_code", "sent_bytes", "received_bytes", "sent_rate", "received_rate"}}
	row := func(kind string, p server.Party, since time.Time) output.Row {
		return output.Row{"type": kind, "person": p.Person, "person_code": p.PersonCode, "machine": p.Machine,
			"machine_code": p.MachineCode, "since": since.Format(time.RFC3339)}
	}
	for _, m := range live.Machines {
		rows.Rows = append(rows.Rows, row("machine", m.Party, m.Since))
	}
	for _, c := range live.Connections {
		r := row("connection", c.From, c.Since)
		r["service"], r["to_person"], r["to_person_code"], r["to_machine"], r["to_machine_code"] =
			c.Service, c.To.Person, c.To.PersonCode, c.To.Machine, c.To.MachineCode
		r["sent_bytes"], r["received_bytes"], r["sent_rate"], r["received_rate"] = c.SentBytes, c.ReceivedBytes, c.SentRate, c.ReceivedRate
		rows.Rows = append(rows.Rows, r)
	}
	return rows
}
