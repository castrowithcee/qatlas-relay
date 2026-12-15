package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

func newPortCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "port",
		Short: "Open ports of this machine that lead to services of others",
		Long: `Open ports of this machine that lead to services of others, for programs that can
only connect to an address. SSH needs none, see "qrelay help ssh".

A port is open on 127.0.0.1 alone, and stays open over a restart of the client
until you close it. Every user of this machine can connect to it, so the client
asks the system who does and turns everyone else away:

- A client that runs for you lets only you in.
- A client that runs as a service of the system lets in who opened the port and
  manages the client, and the users to whom the right is assigned, see
  "qrelay right assign --help". With sudo it is root who opens the port, not you.
- Under Windows such a service cannot tell who connects, so it opens no ports.
  Use the client that runs for you.`,
	}
	dial := modeFlag(cmd, "client", service.DialConnecting, service.DialConnectingClient)
	cmd.AddCommand(newPortListCommand(program, dial), newPortOpenCommand(program, dial), newPortCloseCommand(program, dial))
	return cmd
}

func newPortOpenCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var number int
	cmd := &cobra.Command{
		Use:   "open SERVICE PERSON MACHINE",
		Short: "Open a port to a service of another machine",
		Long: `Open a port to a service of another machine. Without --port the client chooses a
free one:

  qrelay port open web Ada tower --port 8080

"qrelay right list" shows the services that you may reach, with the person and the
machine of each. Both can also be given by their security codes. The port stays
with that person and machine, whatever their names are later.`,
		Args: cobra.ExactArgs(3),
		RunE: func(c *cobra.Command, args []string) error {
			if c.Flags().Changed("port") && number < 1 {
				return failure(&core.Error{Code: output.CodeUsage, Message: "--port needs a number from 1 to 65535", NextStep: "Leave it out to get a free port."})
			}
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			p, err := control.OpenPort(c.Context(), running, control.PortRequest{Port: number,
				Destination: client.Destination{Service: args[0], Person: args[1], Machine: args[2]}})
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "address", Value: p.Address()},
					{Name: "port", Value: int64(p.Number)}, {Name: "service", Value: p.Service}, {Name: "person", Value: p.Person},
					{Name: "machine", Value: p.Machine}, {Name: "user", Value: p.UserName}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "%s leads to %s of %s on %s now, for %s.\n", p.Address(), p.Service, p.Person, p.Machine, p.UserName)
			return err
		},
	}
	cmd.Flags().IntVar(&number, "port", 0, "Number of the port; default: a free one")
	return cmd
}

func newPortListCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Show the open ports and who was turned away",
		Long: `Show the ports that you opened, or all of them if you manage the client. A port
that is not open says why. The column refused counts the connections that were
turned away since the client started, and the latest is shown with its reason.`,
		RunE: func(c *cobra.Command, _ []string) error {
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			list, err := control.Ports(c.Context(), running)
			if err != nil {
				return failure(err)
			}
			table := program.Format() == output.FormatTable
			if len(list) == 0 && table {
				_, err := fmt.Fprintln(c.OutOrStdout(), "No port is open.")
				return err
			}
			rows := output.Collection{Columns: []string{"address", "service", "person", "machine", "user", "open", "refused"}}
			if !table {
				rows.Columns = append(rows.Columns, "port", "person_code", "machine_code", "problem", "last_refusal_at", "last_refusal_reason", "last_refusal_user", "last_refusal")
			}
			for _, p := range list {
				rows.Rows = append(rows.Rows, portRow(p, !table))
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), rows); err != nil || !table {
				return err
			}
			for _, p := range list {
				if text := portNote(p); text != "" {
					if _, err := fmt.Fprintf(c.OutOrStdout(), "\n%s", text); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
}

func portRow(p ports.Port, all bool) output.Row {
	row := output.Row{"address": p.Address(), "service": p.Service, "person": p.Person, "machine": p.Machine, "user": p.UserName,
		"open": p.Open, "refused": int64(p.Refused)}
	if !all {
		return row
	}
	row["port"], row["person_code"], row["machine_code"] = int64(p.Number), p.PersonCode, p.MachineCode
	if p.Problem != "" {
		row["problem"] = p.Problem
	}
	if l := p.Last; l != nil {
		row["last_refusal_at"], row["last_refusal_reason"], row["last_refusal"] = l.At.UTC().Format("2006-01-02T15:04:05Z"), string(l.Reason), l.Message
		if l.UserName != "" {
			row["last_refusal_user"] = l.UserName
		}
	}
	return row
}

// portNote tells a person why a port is not open and whom it turned away last.
func portNote(p ports.Port) string {
	text := ""
	if !p.Open {
		text = fmt.Sprintf("%s is not open: %s\n", p.Address(), p.Problem)
	}
	if l := p.Last; l != nil {
		who := "a program of " + l.UserName
		if l.UserName == "" {
			who = "a program"
		}
		text += fmt.Sprintf("%s turned %s away at %s: %s\n", p.Address(), who, l.At.Local().Format("2006-01-02 15:04:05"), l.Message)
	}
	return text
}

func newPortCloseCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "close PORT",
		Short: "Close a port",
		Long:  `Close a port that you opened, or any port if you manage the client. Its connections end.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			number, err := strconv.Atoi(args[0])
			if err != nil {
				return failure(&core.Error{Code: output.CodeUsage, Message: fmt.Sprintf("%q is no port", args[0]), NextStep: "See the ports with: qrelay port list"})
			}
			running, err := dial(c.Context())
			if err == nil {
				err = control.ClosePort(c.Context(), running, number)
			}
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "port", Value: int64(number)}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Port %d is closed.\n", number)
			return err
		},
	}
}
