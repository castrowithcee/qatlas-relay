package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

func newConnectCommand(_ *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connect SERVICE PERSON MACHINE",
		Short: "Connect standard input and output with a service of another machine",
		Long: `Connect standard input and output with a service of another machine, for programs
that use such a command as their way to a server. SSH calls it ProxyCommand:

  Host tower
    ProxyCommand qrelay connect ssh Ada tower

"qrelay right list" shows the services that you may reach, with the person and the
machine of each. Both can also be given by their security codes.

Standard output carries nothing but the data of the service, whatever --output
says. The command ends when both directions have ended, and fails if the
connection breaks. It needs the running client. Where that is a service of the
system, whoever does not manage it needs an assigned right, see
"qrelay right assign --help". "qrelay help ssh" explains SSH through the relay.`,
		Args: cobra.ExactArgs(3),
	}
	dial := modeFlag(cmd, "client", service.DialConnecting, service.DialConnectingClient)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		running, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		out := c.OutOrStdout()
		// The program that reads standard output has to see the end while the other direction goes on.
		end := func() error {
			if file, ok := out.(io.Closer); ok {
				return file.Close()
			}
			return nil
		}
		return failure(control.Connect(c.Context(), running, client.Destination{Service: args[0], Person: args[1], Machine: args[2]},
			c.InOrStdin(), out, end))
	}
	return cmd
}
