package cli

import (
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func newServiceSwitchCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "switch user|system",
		Short: "Let your client work without anyone signed in, or only for you again",
		Long: `Let your client work without anyone signed in, or only for you again.

"switch system" makes your client a service of the system, which starts with the
machine and works while nobody is signed in. "switch user" makes that service the
client that runs for you while you are signed in.

The key of this machine, its membership and what it shares move along, so in the
relay it stays the same machine and needs no new invitation. The state in the old
place is deleted. Clients of other users stay as they are.

Run it as yourself, not with sudo: it asks for administrator rights where it needs
them, on the terminal or, under Windows, in a window. If a step fails or you
interrupt it, the client goes on in its old mode.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			mode, err := service.ParseMode(args[0])
			if err != nil {
				return failure(err)
			}
			question := "Make the client a service of the system, which works without anyone signed in? This needs administrator rights."
			if mode == state.ModeUser {
				question = "Remove the service of the system and run the client only while you are signed in? This needs administrator rights."
			}
			return gate.Run(cobracli.Request{Question: question}, func() error {
				ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
				defer stop()
				done, err := service.Switch(ctx, mode, true)
				if err != nil {
					return failure(err)
				}
				return writeMoved(c.OutOrStdout(), program.Format(), done)
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func writeMoved(w io.Writer, format output.Format, done service.Moved) error {
	if format != output.FormatTable {
		var left any
		if done.Left != nil {
			left = done.Left.Error()
		}
		return output.Encode(w, format, output.Object{Fields: []output.Field{{Name: "mode", Value: string(done.Mode)},
			{Name: "program", Value: done.Program}, {Name: "left", Value: left}, {Name: "disable_linger", Value: done.DisableLinger}}})
	}
	text := "The client is a service of the system now and starts with the machine.\n"
	if done.Mode == state.ModeUser {
		text = "The client runs for you now and starts whenever you sign in.\n"
		if done.AtBoot {
			text = "The client runs for you now and starts whenever the machine boots.\n"
		}
		if done.Another {
			text += "Manage it with the program that it runs: " + done.Program + "\n"
		}
	}
	if done.Left != nil {
		text += "Its state in the old place could not be deleted and is not used any more: " + done.Left.Error() + "\n"
	}
	if done.DisableLinger != "" {
		text += lingerStays(done.DisableLinger) + "\n"
	}
	_, err := io.WriteString(w, text)
	return err
}

func newServiceMoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "move STEP EXCHANGE [STATE]",
		Short:  "Do the part of a switch that needs administrator rights; \"qrelay service switch\" calls this",
		Hidden: true,
		Args:   cobra.RangeArgs(2, 3),
		RunE: func(c *cobra.Command, args []string) error {
			// An interrupt from the terminal reaches this process as well. The step ends first, and the switch then goes back.
			signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			from := ""
			if len(args) == 3 {
				from = args[2]
			}
			return failure(service.Move(c.Context(), service.Step(args[0]), args[1], from))
		},
	}
}
