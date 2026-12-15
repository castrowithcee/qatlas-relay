package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/transitions"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// updateHost is the source of the self-update. Production code never changes it; tests replace it.
var updateHost = update.ThisHost

const updateLong = `update installs the newest stable release of qrelay, or the release named with
--version, which may be a release candidate or an older release. It replaces
the program where it lies: an installation for your user needs no administrator
rights, one for the whole system does.

It verifies the signature over the checksums of the release against the keys
built into qrelay, then the checksum of the archive, before it changes anything;
any failure leaves the installation unchanged. Then it replaces the program and
its manpage, and the new program runs the transitions of its release for the
stored state, each once. If one fails, it is taken back and the previous program
returns. Your client or a service of the system that runs this program restarts;
one that was stopped stays stopped.

qrelay also updates itself while no connection runs through this machine, see
"qrelay help update auto".

With --list it shows the releases to choose from, with --check the release it
would install. Both change nothing. A development build cannot update; install a
release first.`

// updateFlags are the flags of one call of update.
type updateFlags struct {
	tag         string
	check, list bool
}

func newUpdateCommand(program *cobracli.Program) *cobra.Command {
	var flags updateFlags
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   update.Command,
		Short: "Update qrelay to the newest stable release or to the one named with --version",
		Long:  updateLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			host, err := updateHost()
			if err != nil {
				return updateFailure(err)
			}
			if flags.list {
				return listReleases(c, program, update.New(host))
			}
			return runUpdate(c, program, gate, update.New(host), flags)
		},
	}
	cmd.Flags().StringVar(&flags.tag, "version", "", "Release to install, such as v1.2.3 or v1.2.3-rc.1; default: the newest stable release")
	cmd.Flags().BoolVar(&flags.check, "check", false, "Show what would be installed, change nothing")
	cmd.Flags().BoolVar(&flags.list, "list", false, "Show the releases to choose from, change nothing")
	cmd.MarkFlagsMutuallyExclusive("list", "check")
	cmd.MarkFlagsMutuallyExclusive("list", "version")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.AddCommand(newAutoCommand(program), newMigrateCommand(program))
	return cmd
}

func listReleases(c *cobra.Command, program *cobracli.Program, updater *update.Updater) error {
	entries, err := updater.List(c.Context())
	if err != nil {
		return updateFailure(err)
	}
	list := output.Collection{Columns: []string{"version", "installed", "older", "prerelease"}}
	for _, e := range entries {
		list.Rows = append(list.Rows, output.Row{"version": e.Version, "installed": e.Current, "older": e.Older, "prerelease": e.Prerelease})
	}
	return output.Encode(c.OutOrStdout(), program.Format(), list)
}

func runUpdate(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, updater *update.Updater, flags updateFlags) error {
	target, err := updater.Find(c.Context(), flags.tag)
	if _, ok := errors.AsType[*selfupdate.TargetError](err); ok {
		return &cli.Failure{Code: output.CodeUsage, Usage: true, Message: err.Error(),
			NextStep: "Run 'qrelay update --list' to see the releases to choose from."}
	}
	if err != nil {
		return updateFailure(err)
	}
	installed := updater.Installed()
	if target.Current || flags.check {
		return emitUpdate(c, program, installed, target.Version, false)
	}
	question := updateQuestion(installed, updater.Consequences(target))
	return gate.Run(cobracli.Request{Question: question}, func() error {
		err := updater.Install(c.Context(), target, c.ErrOrStderr())
		if unfinished, ok := errors.AsType[*update.Unfinished](err); ok {
			if err := unfinished.Transitions; err != nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: not all transitions ran: %v\nRun 'qrelay update %s' to retry.\n", err, update.MigrateCommand)
			}
			if err := unfinished.Restart; err != nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %v\nRestart the service yourself, so that it runs the new release.\n", err)
			}
		} else if err != nil {
			return updateFailure(err)
		}
		return emitUpdate(c, program, installed, target.Version, true)
	})
}

// updateQuestion words the question from what installing does on this machine now.
func updateQuestion(installed string, q selfupdate.Consequences) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Update qrelay from %s to %s.", installed, q.Version)
	if q.Older {
		b.WriteString(" This is an older release than the one running.")
	}
	if q.Prerelease {
		b.WriteString(" This is a release candidate.")
	}
	if q.RenamesRunning {
		b.WriteString(" The running program is moved aside and removed the next time qrelay starts.")
	}
	if q.OtherProcesses > 0 {
		fmt.Fprintf(&b, " Other running qrelay processes (%d) keep the old version until they restart.", q.OtherProcesses)
	}
	return b.String()
}

// updateFailure is a failed update or release lookup; the message says whether the installation changed.
func updateFailure(err error) error {
	f := &cli.Failure{Code: output.CodeRuntime, Message: "update: " + err.Error(), Cause: err,
		NextStep: "Read the message: the installation is unchanged unless it says otherwise. Fix the cause, then run the command again."}
	switch {
	case errors.Is(err, selfupdate.ErrDevelopmentBuild):
		f.Message = "update: a development build cannot update itself"
		f.NextStep = "Install a release, see 'qrelay help install'."
	case errors.Is(err, fs.ErrPermission):
		f.NextStep = "The installation is unchanged. qrelay lies in a folder your user may not write: run the command with administrator rights."
	}
	return f
}

// emitUpdate reports the installed version, the release found and whether it was installed.
func emitUpdate(c *cobra.Command, program *cobracli.Program, installed, target string, updated bool) error {
	differs := installed != target
	if program.Format() == output.FormatTable {
		text := fmt.Sprintf("qrelay %s is up to date", installed)
		switch {
		case updated:
			text = fmt.Sprintf("qrelay updated from %s to %s", installed, target)
		case differs:
			text = fmt.Sprintf("qrelay %s can be updated to %s", installed, target)
		}
		_, err := fmt.Fprintln(c.OutOrStdout(), text)
		return err
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "installed", Value: installed},
		{Name: "version", Value: target},
		{Name: "update_available", Value: differs && !updated},
		{Name: "updated", Value: updated},
	}})
}

func newMigrateCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:    update.MigrateCommand + " [previous-version]",
		Short:  "Run the transitions of this release for state that an earlier one wrote",
		Hidden: true,
		Long: `migrate is run by the self-update in the newly installed program after the files
are replaced; the update passes the version that was installed before. It runs
every transition that has not run yet, in order, and reports each on standard
error. If one fails, every transition of the run is taken back and the command
ends with exit code 79, so that the update puts the previous program back. A
repeated run changes nothing more.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, _ []string) error {
			err := transitions.AfterUpdate(c.Context(), c.ErrOrStderr())
			if err == nil {
				return output.Encode(c.OutOrStdout(), program.Format(),
					output.Object{Fields: []output.Field{{Name: "migrated", Value: true}}})
			}
			return migrateFailure(err)
		},
	}
}

// migrateFailure tells the update with its exit code whether the previous program can return.
func migrateFailure(err error) error {
	f := &cli.Failure{Code: output.CodeRuntime, Message: "update " + update.MigrateCommand + ": " + err.Error(), Cause: err,
		NextStep: "Fix the cause named in the message, then run 'qrelay update " + update.MigrateCommand + "' again."}
	if transitions.Reverted(err) {
		return &cobracli.Exit{Code: selfupdate.ExitTransitionReverted, Err: f}
	}
	return f
}
