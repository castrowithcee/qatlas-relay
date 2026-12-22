package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

const checkHelp = `The check opens a connection to the service on its machine and closes it at once,
without sending data. It runs only when you ask for it.

The result is one of these states, the field "state" with --output json:

  reachable        the service takes connections
  no-answer        the machine answers, its service does not
  machine-offline  the machine of the service is not connected to the relay
  client-offline   this client is not connected to the relay
  not-checkable    the server or the client of the machine needs an update,
                   the field "update" names it: server or peer

The command exits with 0 only if the service is reachable, otherwise with 1, and
the result stands on standard output all the same.`

// unreachable is the diagnostic of a check that did not find its service reachable, or nil.
func unreachable(c core.Check) error {
	f := &kitcli.Failure{Code: output.CodeUnreachable}
	switch {
	case c.State == core.Reachable:
		return nil
	case c.State == core.NoAnswer:
		f.Message, f.NextStep = "the service does not answer", "Check that it runs on its machine."
	case c.State == core.MachineOffline:
		f.Message, f.NextStep = "the machine with the service is not connected to the relay", "Try again when it is."
	case c.State == core.ClientOffline:
		f.Message, f.NextStep = "this client is not connected to its relay", "See its state with: qrelay status"
	case c.Update == core.UpdateServer:
		f.Message, f.NextStep = "the service cannot be checked, the server of the relay needs an update", "Ask the operator of the relay to update it."
	case c.Update == core.UpdatePeer:
		f.Message, f.NextStep = "the service cannot be checked, qrelay on the machine with the service needs an update", "Ask its owner to update it."
	default:
		f.Message, f.NextStep = "the service cannot be checked", "Try again later."
	}
	return f
}

// writeCheck writes the result after the fields that say what was checked, and fails unless it is reachable.
func writeCheck(c *cobra.Command, program *cobracli.Program, check core.Check, of ...output.Field) error {
	fields := append(of, output.Field{Name: "state", Value: string(check.State)})
	if check.Update != "" {
		fields = append(fields, output.Field{Name: "update", Value: string(check.Update)})
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields}); err != nil {
		return err
	}
	return unreachable(check)
}

func newShareCheckCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "check [NAME]",
		Short: "Check whether shared services take connections",
		Long: `Check whether the service shared under NAME takes connections, or all of them
without a name. It needs no relay.

` + checkHelp + `

A share that does not answer says why in the columns reason and message.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			list, err := control.CheckShares(c.Context(), running, name)
			if err != nil {
				return failure(err)
			}
			if len(list) == 0 && program.Format() == output.FormatTable {
				_, err := fmt.Fprintln(c.OutOrStdout(), "This machine shares nothing.")
				return err
			}
			rows := output.Collection{Columns: []string{"name", "state", "reason", "message"}}
			failed := 0
			for _, h := range list {
				row := output.Row{"name": h.Name, "state": string(h.State)}
				if h.State != core.Reachable {
					failed++
					row["reason"], row["message"] = string(h.Reason), h.Message
				}
				rows.Rows = append(rows.Rows, row)
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), rows); err != nil || failed == 0 {
				return err
			}
			return &kitcli.Failure{Code: output.CodeUnreachable, Message: fmt.Sprintf("%d of %d shared services take no connections", failed, len(list)),
				NextStep: "Start them, or give them another target with: qrelay share change NAME TARGET"}
		},
	}
}

func newRightCheckCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check SERVICE PERSON MACHINE",
		Short: "Check whether a service of another machine takes connections",
		Long: `Check whether a service of another machine takes connections, one that you have a
right to. It is named as for "qrelay connect", and without a right the command
fails as that one does. It needs no right to manage the client: where that is a
service of the system, an assigned right is enough.

` + checkHelp,
		Args: cobra.ExactArgs(3),
	}
	dial := modeFlag(cmd, "client", service.DialConnecting, service.DialConnectingClient)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		running, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		check, err := control.CheckService(c.Context(), running, client.Destination{Service: args[0], Person: args[1], Machine: args[2]})
		if err != nil {
			return failure(err)
		}
		return writeCheck(c, program, check, output.Field{Name: "service", Value: args[0]}, output.Field{Name: "person", Value: args[1]},
			output.Field{Name: "machine", Value: args[2]})
	}
	return cmd
}

func newPortCheckCommand(program *cobracli.Program, dial finder) *cobra.Command {
	return &cobra.Command{
		Use:   "check PORT",
		Short: "Check whether the service behind a port takes connections",
		Long: `Check whether the service behind a port of this machine takes connections, with
the rights of a connection to that port.

` + checkHelp,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			number, err := portNumber(args[0])
			if err != nil {
				return err
			}
			running, err := dial(c.Context())
			if err != nil {
				return failure(err)
			}
			check, err := control.CheckPort(c.Context(), running, number)
			if err != nil {
				return failure(err)
			}
			return writeCheck(c, program, check, output.Field{Name: "port", Value: int64(number)})
		},
	}
}

func portNumber(arg string) (int, error) {
	number, err := strconv.Atoi(arg)
	if err != nil {
		return 0, failure(&core.Error{Code: output.CodeUsage, Message: fmt.Sprintf("%q is no port", arg), NextStep: "See the ports with: qrelay port list"})
	}
	return number, nil
}
