package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/setup"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const passwordFlagHelp = "Read the password from the first line of the standard input"

// readPassword asks for a password on the terminal, or reads it from in. It never comes from an argument, which other
// users of the machine could see.
func readPassword(in io.Reader, fromInput, twice bool) (string, error) {
	if fromInput {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	password, err := askPassword("Password of the export: ")
	if err != nil || !twice {
		return password, err
	}
	if err := server.CheckPassword(password); err != nil {
		return "", err
	}
	again, err := askPassword("The same password again: ")
	if err == nil && again != password {
		err = &core.Error{Code: output.CodeUsage, Message: "the two passwords differ", NextStep: "Repeat the command."}
	}
	return password, err
}

func askPassword(prompt string) (string, error) {
	password, err := vault.ReadPassphrase(prompt)
	if errors.Is(err, vault.ErrNoTerminal) {
		return "", &core.Error{Code: output.CodeUsage, Message: "no terminal is there to ask for the password",
			NextStep: "Pass it to the standard input and use --password-stdin."}
	}
	return password, err
}

func newServerExportCommand(program *cobracli.Program) *cobra.Command {
	var fromInput bool
	cmd := &cobra.Command{
		Use:   "export FILE",
		Short: "Write the whole server to an encrypted file",
		Long: `Write the whole server to a new file that is encrypted with a password: its key,
the members with their machines, the groups, the rights, the open invitations
and the names of the relay and its operator. "qrelay server import" goes on with
it on another machine. Streams and connections go on meanwhile.

Whoever has the file and the password can pose as this server. Use a long
password, keep it apart from the file, and delete the file after the move.

The route in the reverse proxy and the certificate stay here. What changes after
the export is not in the file, so stop this server before the new one takes over:

  qrelay service remove server

This needs the running server and the right to manage it, see
"qrelay invite --help".`,
		Args: cobra.ExactArgs(1),
	}
	dial := serverFlag(cmd)
	cmd.Flags().BoolVar(&fromInput, "password-stdin", false, passwordFlagHelp)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		password, err := readPassword(os.Stdin, fromInput, true)
		if err != nil {
			return failure(err)
		}
		export, err := control.Export(c.Context(), relay, password)
		if err == nil {
			err = server.WriteExport(args[0], export)
		}
		if err != nil {
			return failure(err)
		}
		if program.Format() != output.FormatTable {
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "file", Value: args[0]}, {Name: "bytes", Value: len(export)}}})
		}
		_, err = fmt.Fprintf(c.OutOrStdout(), "The server is in %s. Go on with it on another machine with: qrelay server import\n", args[0])
		return err
	}
	return cmd
}

const serverImportHelp = `Go on with an exported server on this machine, with its key, members, groups and
rights. The clients need no new invitation: they come as soon as the domain leads
to this machine.

  sudo qrelay server import relay.export

The command asks for the password of the export. Then it sets this machine up
like "qrelay server setup", with the domain and the names from the export, and
takes the same options for port 443. It shows every change and asks before it
makes any.

1. Export the server on the old machine and copy the file here.
2. Import it here. The test through the reverse proxy works before the domain
   leads here; only the certificate may have to wait for that.
3. Remove the server on the old machine: qrelay service remove server
4. Change the address of the domain in the DNS to this machine.

Where a server is set up already, or left its state, --replace is needed: the
members of that one cannot connect any more. Its state stays aside in its folder.
If a step fails, everything is as before. Needs administrator rights.`

func newServerImportCommand(program *cobracli.Program) *cobra.Command {
	var f setupFlags
	var fromInput bool
	var mode string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "import FILE",
		Short: "Go on with an exported server on this machine",
		Long:  serverImportHelp,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			r, err := f.request()
			if err != nil {
				return failure(err)
			}
			m, err := service.ParseMode(mode)
			if err != nil {
				return failure(err)
			}
			password, err := readPassword(os.Stdin, fromInput, false)
			if err != nil {
				return failure(err)
			}
			backup, err := server.ReadExport(c.Context(), args[0], password)
			if err != nil {
				return failure(err)
			}
			if r.Import = &backup; m == state.ModeUser {
				return importForUser(c, program, r)
			}
			return runSetup(c, program, gate, r)
		},
	}
	f.register(cmd.Flags())
	cmd.Flags().StringVar(&f.r.Domain, "domain", "", "Another domain than the one of the export; the clients keep to the old one")
	cmd.Flags().BoolVar(&f.r.Replace, "replace", false, "Replace the server that this machine has")
	cmd.Flags().BoolVar(&fromInput, "password-stdin", false, passwordFlagHelp)
	cmd.Flags().StringVar(&mode, "mode", string(state.ModeSystem), "system, or user for a test server that does not run")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func importForUser(c *cobra.Command, program *cobracli.Program, r setup.Request) error {
	if err := setup.ImportForUser(c.Context(), r.Import, r.Replace); err != nil {
		return failure(err)
	}
	if program.Format() != output.FormatTable {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "relay", Value: r.Import.Relay}}})
	}
	_, err := fmt.Fprintln(c.OutOrStdout(), "The server of the export is in place. Start it with: qrelay service run server --mode user")
	return err
}
