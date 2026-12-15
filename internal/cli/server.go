package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
)

// The setup of the server. Production code never changes them; tests replace them.
var (
	prepareServer = setup.Prepare
	applyServer   = setup.Apply
)

func newServerCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run the server of a relay on this machine",
		Long: `Run the server of a relay on this machine: it admits the members and connects
their machines without seeing any content. Only Linux is supported.

"qrelay status" shows how the server is reached, and
"qrelay service remove server" removes it with its route.`,
	}
	cmd.AddCommand(newServerSetupCommand(program))
	return cmd
}

func newServerSetupCommand(program *cobracli.Program) *cobra.Command {
	var r setup.Request
	var kind, install string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "setup <domain>",
		Short: "Set up this machine as the server of a relay behind its reverse proxy",
		Long: `Set up this machine as the server of a relay. The clients connect to the
domain, which has to lead to this machine.

Port 443 stays with the Caddy, Traefik or nginx that runs here, as a program of
the system or in a Docker container. qrelay writes a file of its own with the
route for the domain and changes no entry that is there already. Caddy gets one
line at the end of its Caddyfile where that imports no folder. The proxy checks
its configuration before it loads it; if it refuses, everything is as before.

The relay listens only on this machine, at an address the proxy reaches. The
command ends with a test connection through the proxy.

Where no reverse proxy runs, --install brings one on Debian and Ubuntu: Caddy from
the package source of its vendor, which the system keeps up to date, or the newest
Traefik 3 from the releases of its vendor, which you update yourself. It gets the
certificate for the domain from Let's Encrypt, other services can use it as well,
and it stays when the server is removed.

nginx needs a certificate for the domain: one of certbot is found, others are
named with --certificate and --key. Traefik needs a folder of the file provider.

Needs administrator rights and asks for a confirmation after it has shown every
change. Run it again to change the domain or the names. Like "qrelay service
install" it also sets up the job that updates qrelay, see "qrelay help service".`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			var err error
			r.Domain = args[0]
			if r.Proxy, err = proxy.ParseKind(kind); err == nil {
				r.Install, err = proxy.ParseKind(install)
			}
			if err != nil {
				return failure(err)
			}
			plan, err := prepareServer(c.Context(), r)
			if err != nil {
				return failure(err)
			}
			question := fmt.Sprintf("%s\n\nSet up this machine as the server of the relay \"%s\" at https://%s behind %s?",
				plan.Route.Preview(), plan.Config.Relay, plan.Config.Domain, plan.Route.Proxy)
			return gate.Run(cobracli.Request{Question: question}, func() error {
				return runServerSetup(c, program, plan)
			})
		},
	}
	serverSetupFlags(cmd.Flags(), &r, &kind, &install)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func serverSetupFlags(flags *pflag.FlagSet, r *setup.Request, kind, install *string) {
	flags.StringVar(&r.Relay, "name", "", "Name of the relay; default: the domain")
	flags.StringVar(&r.Operator, "operator", "", "Name of the person who runs the relay, shown to its members")
	flags.StringVar(kind, "proxy", "", "Reverse proxy to use where several run: caddy, traefik or nginx")
	flags.StringVar(install, "install", "", "Reverse proxy to install where none runs: caddy or traefik")
	flags.StringVar(&r.Certificate, "certificate", "", "File with the certificate of the domain, for nginx")
	flags.StringVar(&r.Key, "key", "", "File with the key of the certificate, for nginx")
	flags.StringVar(&r.Resolver, "cert-resolver", "", "Certificate resolver to use where Traefik has several")
}

func runServerSetup(c *cobra.Command, program *cobracli.Program, plan setup.Plan) error {
	done, err := applyServer(context.WithoutCancel(c.Context()), plan, true)
	if err != nil {
		return failure(err)
	}
	if program.Format() != output.FormatTable {
		fields := []output.Field{{Name: "address", Value: done.Address}, {Name: "proxy", Value: done.Proxy},
			{Name: "listen", Value: done.Listen}}
		if done.Warning != "" {
			fields = append(fields, output.Field{Name: "warning", Value: done.Warning})
		}
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
	}
	fmt.Fprintf(c.OutOrStdout(), "The server runs. Clients reach it at %s through %s.\n", done.Address, done.Proxy)
	if done.Warning != "" {
		fmt.Fprintln(c.OutOrStdout(), done.Warning)
	}
	return nil
}
