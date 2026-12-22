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
"qrelay service remove server" removes it with its route. To move it to another
machine, use "qrelay server export" here and "qrelay server import" there.`,
	}
	cmd.AddCommand(newServerSetupCommand(program), newServerExportCommand(program), newServerImportCommand(program),
		newServerConnectionsCommand(program),
		newServerHistoryCommand(program))
	return cmd
}

const serverSetupHelp = `Set up this machine as the server of a relay. The clients connect to the
domain, which has to lead to this machine. Without a domain a later setup keeps
the one there is.

Port 443 stays with the Caddy, Traefik or nginx that runs here, as a program of
the system or in a Docker container. qrelay writes a file of its own with the
route for the domain and changes no entry that is there already. Caddy gets one
line at the end of its Caddyfile where that imports no folder. The proxy checks
its configuration before it loads it; if it refuses, everything is as before.

The relay listens only on this machine, at an address the proxy reaches. The
command ends with a test connection through the proxy.

On RHEL 9 and 10 and related systems with SELinux enforcing, a proxy may not
connect to the relay. qrelay then turns httpd_can_network_connect on and turns it
off again when the server is removed or takes port 443, but only if it turned it
on itself. Where firewalld closes port 80 or 443 there, the command tells how to
open it; qrelay never changes the firewall.

Where no reverse proxy runs, --install brings one on Debian, Ubuntu, and RHEL 9
and 10 with related systems: Caddy from the package source of its vendor, which
the system keeps up to date, or the newest Traefik 3 from the releases of its
vendor, which you update yourself. It gets the certificate for the domain from
Let's Encrypt, other services can use it as well, and it stays when the server is
removed. On RHEL, the source of Caddy has no packages for architectures other
than x86_64 and aarch64, and its package turns httpd_can_network_connect on for
good.

nginx needs a certificate for the domain: one of certbot is found, others are
named with --certificate and --key. Traefik needs a folder of the file provider.

With --port-443 the relay takes the port itself and gets the certificate for the
domain from Let's Encrypt, whose terms of service apply. No other service can use
the port then, so this is for a machine that serves only the relay.

Switch between these ways at any time with one of --proxy, --install and
--port-443. The proxy that loses the port is stopped, with every other site behind
it, and keeps its route: --proxy any starts it again. The clients notice nothing
but a short interruption. A switch that fails leaves the old way in place.

Needs administrator rights and asks for a confirmation after it has shown every
change. Run it again to change the domain or the names. Like "qrelay service
install" it also sets up the job that updates qrelay, see "qrelay help service".`

func newServerSetupCommand(program *cobracli.Program) *cobra.Command {
	var f setupFlags
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "setup [domain]",
		Short: "Set up this machine as the server of a relay, or change how it is reached",
		Long:  serverSetupHelp,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) > 0 {
				f.r.Domain = args[0]
			}
			r, err := f.request()
			if err != nil {
				return failure(err)
			}
			return runSetup(c, program, gate, r)
		},
	}
	f.register(cmd.Flags())
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

// runSetup plans the setup of the server, asks about the plan and carries it out.
func runSetup(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, r setup.Request) error {
	plan, err := prepareServer(c.Context(), r)
	if err != nil {
		return failure(err)
	}
	way := "on port 443"
	if proxy := plan.Way(); proxy != "" {
		way = "behind " + proxy
	}
	question := fmt.Sprintf("%s\n\nSet up this machine as the server of the relay \"%s\" at https://%s %s?",
		plan.Preview(), plan.Config.Relay, plan.Config.Domain, way)
	return gate.Run(cobracli.Request{Question: question}, func() error {
		return runServerSetup(c, program, plan)
	})
}

// setupFlags are the options that say how the server is reached.
type setupFlags struct {
	r             setup.Request
	kind, install string
}

func (f *setupFlags) request() (setup.Request, error) {
	r, err := f.r, error(nil)
	if r.Proxy, err = proxy.ParseKind(f.kind); err == nil {
		r.Install, err = proxy.ParseKind(f.install)
	}
	return r, err
}

func (f *setupFlags) register(flags *pflag.FlagSet) {
	r := &f.r
	flags.StringVar(&r.Relay, "name", "", "Name of the relay; default: the domain")
	flags.StringVar(&r.Operator, "operator", "", "Name of the person who runs the relay, shown to its members")
	flags.StringVar(&f.kind, "proxy", "", "Reverse proxy to use or to switch back to: caddy, traefik, nginx or any")
	flags.StringVar(&f.install, "install", "", "Reverse proxy to install: caddy or traefik")
	flags.BoolVar(&r.Direct, "port-443", false, "Let the relay take port 443 itself, without a reverse proxy")
	flags.StringVar(&r.Certificate, "certificate", "", "File with the certificate of the domain, for nginx")
	flags.StringVar(&r.Key, "key", "", "File with the key of the certificate, for nginx")
	flags.StringVar(&r.Resolver, "cert-resolver", "", "Certificate resolver to use where Traefik has several")
}

// port443 says who serves the port: the relay itself or a reverse proxy.
func port443(proxy string) string {
	if proxy == "" {
		return "relay"
	}
	return "proxy"
}

func runServerSetup(c *cobra.Command, program *cobracli.Program, plan setup.Plan) error {
	done, err := applyServer(context.WithoutCancel(c.Context()), plan, true)
	if err != nil {
		return failure(err)
	}
	if program.Format() != output.FormatTable {
		fields := []output.Field{{Name: "address", Value: done.Address}, {Name: "port_443", Value: port443(done.Proxy)},
			{Name: "proxy", Value: done.Proxy}, {Name: "listen", Value: done.Listen}}
		if done.Warning != "" {
			fields = append(fields, output.Field{Name: "warning", Value: done.Warning})
		}
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
	}
	way := "on its own port 443"
	if done.Proxy != "" {
		way = "through " + done.Proxy
	}
	fmt.Fprintf(c.OutOrStdout(), "The server runs. Clients reach it at %s %s.\n", done.Address, way)
	if done.Warning != "" {
		fmt.Fprintln(c.OutOrStdout(), done.Warning)
	}
	return nil
}
