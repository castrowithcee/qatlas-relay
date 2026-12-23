package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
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
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

func newServiceCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Run the client for you or a role as a service of the system",
		Long: `Run the client for you, or a role as a service of the system.

The client runs for the signed-in user unless you choose otherwise: it starts
when you sign in, ends when you sign out and needs no administrator rights.
Every user of a machine has a client of their own, with its own key, and only
that user manages it. It updates its program itself.

With --mode system a role works without anyone signed in. Each role is its own
service with its own unprivileged account: qrelay for the client,
qrelay-server for the server. The client is a systemd service under
Linux, a launchd daemon under macOS and a Windows service under Windows. The
server runs only under Linux.

With the first service the system gets the job ` + service.UpdaterName + `. It starts every 15
minutes with administrator rights, which the services do not have, and updates
their program, see "qrelay help update auto". It goes with the last service.

Under Linux a service can write only to its state folder. Root, under Windows
administrators, and the members of a group manage the running client. The group
is ` + control.Group + ` under Linux, ` + control.AdminsGroup + ` under macOS and Windows. Root and
those of ` + control.ServerGroup + ` manage the running server. Those of ` + control.UsersGroup + ` connect
through the client with the rights that a manager assigned to them, see
"qrelay right assign --help".`,
	}
	cmd.AddCommand(newServiceInstallCommand(program), newServiceRemoveCommand(program), newServiceSwitchCommand(program),
		newServiceRunCommand(), newServiceMoveCommand())
	return cmd
}

const serviceInstallLong = `Set up and start a role.

The client runs for you: it starts now and whenever you sign in, as a service of
your systemd under Linux, as a launch agent under macOS and by an entry of your
registry under Windows. This needs no administrator rights, but qrelay has to be
installed for your user, see "qrelay help install". On a machine whose client
runs as a service of the system that one stays, and nothing is set up unless you
ask for a client of your own with --mode user.

With --mode system the client is a service of the system and starts with the
machine, like the server always does. That needs administrator rights. Under
Linux the program has to be at /usr/local/bin/qrelay. Under macOS and Windows
this copies it to where the service starts it: /usr/local/bin/qrelay or
qrelay\qrelay.exe in the folder for programs.

The first of these services brings the job ` + service.UpdaterName + ` with it, which updates
the program with administrator rights. It is left out where others than
administrators can change the program, a file that comes with it or their
folders.

With --at-boot under Linux your own client also starts when the machine boots
and keeps running after you sign out. This enables lingering for your user,
which applies to all your services, so it asks first. Where the system leaves
that to an administrator, the client keeps starting when you sign in and the
command for one is shown. A home folder that is encrypted and opened only when
you sign in keeps the client from starting before that. macOS and Windows have
no such option, use --mode system there.

What is already set up is renewed and restarted. The server asks for a confirmation, because it relays the connections of all
members. "qrelay server setup" does this and also gives it a route in the
reverse proxy of this machine.`

func newServiceInstallCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	var modeName string
	var atBoot bool
	cmd := &cobra.Command{
		Use:   "install client|server",
		Short: "Set up and start a role",
		Long:  serviceInstallLong,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			role, err := service.ParseRole(args[0])
			if err != nil {
				return failure(err)
			}
			if err := service.Supported(role); err != nil {
				return failure(err)
			}
			mode, err := serviceMode(c.Context(), role, modeName)
			if err != nil {
				return failure(err)
			}
			if mode == state.ModeUser {
				return installForUser(c, program, gate, atBoot)
			}
			if atBoot {
				return failure(&core.Error{Code: output.CodeUsage, Message: "--at-boot is for your own client, a service of the system starts with the machine anyway",
					NextStep: "Leave out --at-boot, or set up your own client with --mode user."})
			}
			if modeName == "" && role == state.RoleClient {
				return keepSystemClient(c.OutOrStdout(), program.Format())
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
				return writeInstalled(c.OutOrStdout(), program.Format(), done)
			})
		},
	}
	serviceModeFlag(cmd, &modeName)
	cmd.Flags().BoolVar(&atBoot, "at-boot", false, "Under Linux, start your own client when the machine boots and keep it after you sign out; enables lingering")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func serviceModeFlag(cmd *cobra.Command, name *string) {
	cmd.Flags().StringVar(name, "mode", "", "On whose behalf the role runs: user or system; default: user for the client, system for the server")
}

// serviceMode is the mode that a person means who names none, or the named one.
func serviceMode(ctx context.Context, role state.Role, name string) (state.Mode, error) {
	if role == state.RoleServer {
		if name != "" && name != string(state.ModeSystem) {
			return "", &core.Error{Code: output.CodeUsage, Message: "the server runs only as a service of the system", NextStep: "Leave out --mode."}
		}
		return state.ModeSystem, nil
	}
	if name == "" {
		return service.DefaultClientMode(ctx), nil
	}
	return service.ParseMode(name)
}

// ownSetup sets up the client of the signed-in user; tests replace it without changing a machine.
var ownSetup = struct {
	check   func(context.Context) (bool, error)
	install func(context.Context) (service.Installed, error)
	atBoot  func(context.Context) (string, error)
}{service.CheckAtBoot, service.InstallForUser, service.StartAtBoot}

const lingerQuestion = "Enable lingering for your user, so your client starts when the machine boots? " +
	"It applies to all your services: they start at boot and keep running after you sign out."

func installForUser(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, atBoot bool) error {
	var question string
	if atBoot {
		lingering, err := ownSetup.check(c.Context())
		if err != nil {
			return failure(err)
		}
		if !lingering {
			question = lingerQuestion
		}
	}
	return gate.Run(cobracli.Request{Question: question}, func() error {
		done, err := ownSetup.install(c.Context())
		if err != nil {
			return failure(err)
		}
		if atBoot && done.Start != service.AtBoot {
			if done.AdminCommand, err = ownSetup.atBoot(c.Context()); err != nil {
				return failure(err)
			}
			if done.AdminCommand == "" {
				done.Start = service.AtBoot
			}
		}
		return writeInstalled(c.OutOrStdout(), program.Format(), done)
	})
}

// keepSystemClient tells why nothing was set up on a machine whose client is a service of the system.
func keepSystemClient(w io.Writer, format output.Format) error {
	if format != output.FormatTable {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "service", Value: service.Name(state.RoleClient)}, {Name: "mode", Value: string(state.ModeSystem)}, {Name: "kept", Value: true}}})
	}
	_, err := fmt.Fprintln(w, "The client of this machine is a service of the system already and stays that, so nothing was set up.\n"+
		"To renew it: qrelay service install client --mode system\n"+
		"For a client of your own beside it: qrelay service install client --mode user")
	return err
}

// writeInstalled tells about a service after its setup.
func writeInstalled(w io.Writer, format output.Format, done service.Installed) error {
	if format != output.FormatTable {
		fields := []output.Field{
			{Name: "service", Value: done.Name}, {Name: "mode", Value: string(done.Mode)}, {Name: "program", Value: done.Program}, {Name: "unit", Value: done.Unit},
			{Name: "state", Value: done.State}, {Name: "shadowed", Value: done.Shadowed},
			{Name: "updater", Value: done.Updater}, {Name: "no_updater", Value: done.NoUpdater}}
		if done.Mode == state.ModeUser {
			fields = append(fields, output.Field{Name: "start", Value: string(done.Start)}, output.Field{Name: "admin_command", Value: done.AdminCommand})
		}
		return output.Encode(w, format, output.Object{Fields: fields})
	}
	if done.Mode == state.ModeUser {
		return writeInstalledForUser(w, done)
	}
	fmt.Fprintf(w, "The service %s is set up and runs.\n", done.Name)
	if done.Copied {
		fmt.Fprintf(w, "It runs its own copy of the program, which is updated on its own:\n  \"%s\" update\n", done.Program)
	}
	if done.Group != "" {
		who := "Root"
		if runtime.GOOS == "windows" {
			who = "Administrators"
		}
		fmt.Fprintf(w, "%s and the members of the group %s manage it. Join and sign in again:\n  %s\n", who, done.Group, done.Join)
	}
	if done.Shadowed {
		fmt.Fprintf(w, "Your own unit in /etc/systemd/system overrides %s.\n", done.Unit)
	}
	if done.NoUpdater != "" {
		fmt.Fprintf(w, "It does not update itself: %s. Give that path to root, then repeat the command.\n", done.NoUpdater)
		return nil
	}
	fmt.Fprintf(w, "The job %s of the system updates it with administrator rights while no connection runs.\n"+
		"Switch that off with:\n  \"%s\" update auto off\n", done.Updater, done.Program)
	return nil
}

func writeInstalledForUser(w io.Writer, done service.Installed) error {
	text := "The client runs for you and starts whenever you sign in."
	if done.Start == service.AtBoot {
		text = "The client runs for you, starts whenever the machine boots and keeps running after you sign out."
	}
	if done.AdminCommand != "" {
		text += "\nThe system did not let you enable lingering, which starting at boot needs. An administrator can enable it with:\n  " + done.AdminCommand
	}
	_, err := fmt.Fprintln(w, text)
	return err
}

// lingerStays tells that removing the client left lingering on.
func lingerStays(disable string) string {
	return "Lingering stays enabled for your user, because other services of yours may need it. Switch it off with:\n  " + disable
}

func newServiceRemoveCommand(program *cobracli.Program) *cobra.Command {
	var modeName string
	cmd := &cobra.Command{
		Use:   "remove client|server",
		Short: "Stop a role and do not start it any more",
		Long: `Stop a role and do not start it any more. For the client that runs for you this
needs no administrator rights, for a service of the system it does. Lingering
of your user stays enabled, because other services of yours may need it, and the
command that switches it off is shown.

The state folder with the keys of this machine stays, closed to everyone but you
or, for a service of the system, administrators. A later install continues with it. For the server this also removes
its route from the reverse proxy and turns off the SELinux switch that its setup turned on.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			role, err := service.ParseRole(args[0])
			if err != nil {
				return failure(err)
			}
			mode, err := serviceMode(c.Context(), role, modeName)
			if err != nil {
				return failure(err)
			}
			remove := func(ctx context.Context) (string, error) { return service.Remove(ctx, role) }
			switch {
			case role == state.RoleServer:
				remove = setup.Remove
			case mode == state.ModeUser:
				remove = service.RemoveForUser
			}
			dir, err := remove(c.Context())
			if err != nil {
				return failure(err)
			}
			var disable string
			if mode == state.ModeUser {
				disable = service.DisableLingerCommand(c.Context())
			}
			return writeServiceRemoved(c.OutOrStdout(), program.Format(), role, mode, dir, disable)
		},
	}
	serviceModeFlag(cmd, &modeName)
	return cmd
}

func writeServiceRemoved(w io.Writer, format output.Format, role state.Role, mode state.Mode, dir, disable string) error {
	if format != output.FormatTable {
		return output.Encode(w, format, output.Object{Fields: []output.Field{
			{Name: "service", Value: service.Name(role)}, {Name: "mode", Value: string(mode)}, {Name: "state", Value: dir},
			{Name: "disable_linger", Value: disable}}})
	}
	text := fmt.Sprintf("The service %s is removed. Its state stays in %s.", service.Name(role), dir)
	if mode == state.ModeUser {
		text = fmt.Sprintf("Your client is stopped and does not start any more. Its state stays in %s.", dir)
	}
	if disable != "" {
		text += "\n" + lingerStays(disable)
	}
	_, err := fmt.Fprintln(w, text)
	return err
}

func newServiceRunCommand() *cobra.Command {
	var modeName string
	cmd := &cobra.Command{
		Use:   "run client|server",
		Short: "Work as the service of a role; the system calls this",
		Long: `Work as the service of a role until it is stopped. The system calls this.

With --mode user it runs for the signed-in user, with the state of that user and
without administrator rights. Such a client keeps its own program up to date,
see "qrelay help update auto".`,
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
			host, err := updateHost()
			if err != nil {
				return err
			}
			return update.RunRole(ctx, host, role, mode)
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
