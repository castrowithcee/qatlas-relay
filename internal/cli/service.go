package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func newServiceCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Run a role as a service of the system",
		Long: `Run a role as a service of the system, so it works without anyone signed in.

Each role is its own service with its own unprivileged account: qrelay for the
client, qrelay-server for the server. The client is a systemd service under
Linux, a launchd daemon under macOS and a Windows service under Windows. The
server runs only under Linux.

Under Linux a service can write only to its state folder, and root and the
members of the group ` + control.Group + ` manage the running client.`,
	}
	cmd.AddCommand(newServiceInstallCommand(program), newServiceRemoveCommand(program), newServiceRunCommand())
	return cmd
}

func newServiceInstallCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "install client|server",
		Short: "Set up and start the service of a role",
		Long: `Set up and start the service of a role. It starts again with the machine.

Needs administrator rights. Under Linux the program has to be at
/usr/local/bin/qrelay. Under macOS and Windows this copies it to where the
service starts it: /usr/local/bin/qrelay or qrelay\qrelay.exe in the folder for
programs.

For a service that is already set up, this renews its files and restarts it.
The server asks for a confirmation, because it relays the connections of all
members. "qrelay server setup" does this and also gives it a route in the
reverse proxy of this machine.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			role, err := service.ParseRole(args[0])
			if err != nil {
				return failure(err)
			}
			if err := service.Supported(role); err != nil {
				return failure(err)
			}
			var question string
			if role == state.RoleServer {
				question = "Set up this machine as the server of a relay?"
			}
			return gate.Run(cobracli.Request{Question: question}, func() error {
				done, err := service.Install(c.Context(), role, true)
				if err != nil {
					return failure(err)
				}
				if program.Format() != output.FormatTable {
					return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
						{Name: "service", Value: done.Name}, {Name: "program", Value: done.Program}, {Name: "unit", Value: done.Unit},
						{Name: "state", Value: done.State}, {Name: "shadowed", Value: done.Shadowed}}})
				}
				fmt.Fprintf(c.OutOrStdout(), "The service %s is set up and runs.\n", done.Name)
				if done.Copied {
					fmt.Fprintf(c.OutOrStdout(), "It runs its own copy of the program, which is updated on its own:\n  \"%s\" update\n", done.Program)
				}
				if done.Group != "" {
					fmt.Fprintf(c.OutOrStdout(), "Root and the members of the group %s manage it. Join and sign in again:\n  %s\n",
						done.Group, control.JoinCommand)
				}
				if done.Shadowed {
					fmt.Fprintf(c.OutOrStdout(), "Your own unit in /etc/systemd/system overrides %s.\n", done.Unit)
				}
				return nil
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func newServiceRemoveCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "remove client|server",
		Short: "Stop and remove the service of a role",
		Long: `Stop and remove the service of a role. Needs administrator rights.

The state folder with the keys of this machine stays, closed to everyone but
administrators. A later install continues with it. For the server this also removes
its route from the reverse proxy.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			role, err := service.ParseRole(args[0])
			if err != nil {
				return failure(err)
			}
			remove := func(ctx context.Context) (string, error) { return service.Remove(ctx, role) }
			if role == state.RoleServer {
				remove = setup.Remove
			}
			dir, err := remove(c.Context())
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "service", Value: service.Name(role)}, {Name: "state", Value: dir}}})
			}
			fmt.Fprintf(c.OutOrStdout(), "The service %s is removed. Its state stays in %s.\n", service.Name(role), dir)
			return nil
		},
	}
}

func newServiceRunCommand() *cobra.Command {
	var modeName string
	cmd := &cobra.Command{
		Use:   "run client|server",
		Short: "Work as the service of a role; the system calls this",
		Long: `Work as the service of a role until it is stopped. The system calls this.

With --mode user it runs in the foreground for the signed-in user, with the
state of that user and without administrator rights.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			role, err := service.ParseRole(args[0])
			if err != nil {
				return failure(err)
			}
			mode, err := service.ParseMode(modeName)
			if err != nil {
				return failure(err)
			}
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return service.Run(ctx, role, mode)
		},
	}
	cmd.Flags().StringVar(&modeName, "mode", string(state.ModeSystem), "On whose behalf the role runs: system or user")
	return cmd
}

// failure gives an error of the core its code and next step in the diagnostic.
func failure(err error) error {
	var e *core.Error
	if !errors.As(err, &e) {
		return err
	}
	return &kitcli.Failure{Code: e.Code, Message: e.Message, NextStep: e.NextStep, Usage: e.Code == output.CodeUsage, Cause: err}
}
