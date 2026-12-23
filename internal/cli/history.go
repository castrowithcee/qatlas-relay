package cli

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

const historyLong = `Show the history of past connections to services: from which person and machine
to which, the service, when it started and ended, and how much data each
direction carried. "sent" went to the service and "received" came from it. The
server counts the encrypted bytes and sees nothing of what they say, and it
records no network address.

The history is off unless you switch it on. While it is on, the server tells
every client so, and for how long it keeps an entry. "qrelay status" shows that
to the members. It is the word of the server: a member cannot check it.

The connections that ended last come first. --person takes the name or the
security code of a person on either side, removed persons included. --since and
--until take a day such as 2006-01-02 or a time in RFC 3339.

In JSON and the other formats for programs the columns are person, person_code,
machine, machine_code, to_person, to_person_code, to_machine, to_machine_code,
service, started, ended, sent_bytes and received_bytes. A connection starts at
person and machine. A note on stderr says when older entries were left out.

The commands need the running server and the right to manage it, see
"qrelay invite --help".`

func newServerHistoryCommand(program *cobracli.Program) *cobra.Command {
	var filter server.HistoryFilter
	var since, until string
	cmd := &cobra.Command{
		Use:   "history",
		Short: "Show the past connections, and switch the history on or off",
		Long:  historyLong,
		Args:  cobra.NoArgs,
	}
	dial := serverFlag(cmd)
	flags := cmd.Flags()
	flags.StringVar(&filter.Person, "person", "", "Only connections of this person: name or security code")
	flags.StringVar(&since, "since", "", "Only connections open on this day or time, or later")
	flags.StringVar(&until, "until", "", "Only connections open on this day or time, or earlier")
	flags.IntVar(&filter.Limit, "limit", server.DefaultHistoryLimit,
		fmt.Sprintf("Entries to show at most, up to %d", server.MaxHistoryLimit))
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		var err error
		if filter.Since, err = server.ParseHistoryTime(since, false); err == nil {
			filter.Until, err = server.ParseHistoryTime(until, true)
		}
		if err != nil {
			return failure(err)
		}
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		page, err := control.History(c.Context(), relay, filter)
		if err != nil {
			return failure(err)
		}
		if err := showHistory(c.OutOrStdout(), program.Format(), page); err != nil {
			return err
		}
		if page.State.Problem != "" {
			fmt.Fprintln(c.ErrOrStderr(), "The history is incomplete: "+page.State.Problem)
		}
		if page.More {
			fmt.Fprintf(c.ErrOrStderr(), "Older entries are left out. Narrow the filter or raise --limit, up to %d.\n", server.MaxHistoryLimit)
		}
		return nil
	}
	cmd.AddCommand(newHistoryOnCommand(program), newHistoryOffCommand(program), newHistoryKeepCommand(program),
		newHistoryDeleteCommand(program))
	return cmd
}

func showHistory(w io.Writer, format output.Format, page server.HistoryPage) error {
	if format != output.FormatTable {
		return output.Encode(w, format, historyRows(page.Entries))
	}
	state := "The history is off."
	if page.State.Enabled {
		state = fmt.Sprintf("The history is on and keeps each entry for %s.", days(page.State.Days))
	}
	if len(page.Entries) == 0 {
		_, err := fmt.Fprintln(w, state+" No entry to show.")
		return err
	}
	rows := output.Collection{Columns: []string{"from", "to", "service", "started", "ended", "sent", "received"}}
	for _, e := range page.Entries {
		rows.Rows = append(rows.Rows, output.Row{"from": e.From.Person + "/" + e.From.Machine,
			"to": e.To.Person + "/" + e.To.Machine, "service": e.Service, "started": shownTime(e.Started), "ended": shownTime(e.Ended),
			"sent": server.ShownBytes(e.SentBytes), "received": server.ShownBytes(e.ReceivedBytes)})
	}
	if err := output.Encode(w, format, rows); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "\n"+state)
	return err
}

func historyRows(entries []server.PastConnection) output.Collection {
	rows := output.Collection{Columns: []string{"person", "person_code", "machine", "machine_code", "to_person", "to_person_code",
		"to_machine", "to_machine_code", "service", "started", "ended", "sent_bytes", "received_bytes"}}
	for _, e := range entries {
		rows.Rows = append(rows.Rows, output.Row{"person": e.From.Person, "person_code": e.From.PersonCode, "machine": e.From.Machine,
			"machine_code": e.From.MachineCode, "to_person": e.To.Person, "to_person_code": e.To.PersonCode, "to_machine": e.To.Machine,
			"to_machine_code": e.To.MachineCode, "service": e.Service, "started": e.Started.Format(time.RFC3339),
			"ended": e.Ended.Format(time.RFC3339), "sent_bytes": e.SentBytes, "received_bytes": e.ReceivedBytes})
	}
	return rows
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// changeHistory sends a change of the setting and reports the result.
func changeHistory(c *cobra.Command, program *cobracli.Program, dial control.Dialer, change server.HistoryChange) error {
	state, err := control.SetHistory(c.Context(), dial, change)
	if err != nil {
		return failure(err)
	}
	if program.Format() != output.FormatTable {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
			{Name: "history", Value: state.Enabled}, {Name: "history_days", Value: int64(state.Days)}}})
	}
	text := "The history is off. Entries it has stay until they expire after " + days(state.Days) + "."
	if state.Enabled {
		text = "The history is on and keeps each entry for " + days(state.Days) + ". The members are told so."
	}
	_, err = fmt.Fprintln(c.OutOrStdout(), text)
	return err
}

func newHistoryOnCommand(program *cobracli.Program) *cobra.Command {
	var keep int
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "on",
		Short: "Switch the history on",
		Long: `Switch the history of connections on. Every member of the relay then sees that a
history is kept and for how long. Clients of an older release show that only
after their update. A member cannot check what the server says about this.

Connections that already run count from now on. Without --days the entries are
kept as long as before, at first ` + strconv.Itoa(server.DefaultHistoryDays) + ` days. The command asks before it
switches the history on.`,
		Args: cobra.NoArgs,
	}
	dial := serverFlag(cmd)
	cmd.Flags().IntVar(&keep, "days", 0, "Days to keep an entry")
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		change := server.HistoryChange{Enabled: new(true)}
		question := "Keep a history of connections? All members of the relay see that it is kept and for how long. " +
			"Clients of an older release show that only after their update."
		if c.Flags().Changed("days") {
			change.Days = &keep
			question += " Each entry is kept for " + days(keep) + ", older ones are deleted now."
		}
		return gate.Run(cobracli.Request{Question: question}, func() error {
			return changeHistory(c, program, relay, change)
		})
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func newHistoryOffCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "off",
		Short: "Switch the history off",
		Long: `Switch the history of connections off. No new entry is made, also not for the
connections that run now. The entries there are stay until they expire;
"qrelay server history delete" deletes them at once.`,
		Args: cobra.NoArgs,
	}
	dial := serverFlag(cmd)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		return changeHistory(c, program, relay, server.HistoryChange{Enabled: new(false)})
	}
	return cmd
}

func newHistoryKeepCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "keep DAYS",
		Short: "Set how many days the history keeps an entry",
		Long: `Set how many days the history of connections keeps an entry. Entries that are
older are deleted at once, so the command asks before it shortens the time.`,
		Args: cobra.ExactArgs(1),
	}
	dial := serverFlag(cmd)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		keep, err := strconv.Atoi(args[0])
		if err != nil {
			return failure(&core.Error{Code: output.CodeUsage, Message: fmt.Sprintf("%q is no number of days", args[0]),
				NextStep: "Use a number such as " + strconv.Itoa(server.DefaultHistoryDays) + "."})
		}
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		now, err := control.History(c.Context(), relay, server.HistoryFilter{Limit: 1})
		if err != nil {
			return failure(err)
		}
		apply := func() error { return changeHistory(c, program, relay, server.HistoryChange{Days: &keep}) }
		if keep >= now.State.Days || keep < 1 {
			return apply()
		}
		return gate.Run(cobracli.Request{Question: "Keep each entry for " + days(keep) + " only? Older ones are deleted now."}, apply)
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func newHistoryDeleteCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete the whole history now",
		Long: `Delete every entry of the history of connections now. Whether the history is on
stays as it is, and connections that run now are recorded when they end. The
command asks before it deletes.`,
		Args: cobra.NoArgs,
	}
	dial := serverFlag(cmd)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		relay, err := dial(c.Context())
		if err != nil {
			return failure(err)
		}
		return gate.Run(cobracli.Request{Question: "Delete the whole history of connections?"}, func() error {
			n, err := control.DeleteHistory(c.Context(), relay)
			if err != nil {
				return failure(err)
			}
			if program.Format() != output.FormatTable {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "deleted", Value: n}}})
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "Entries deleted: %d.\n", n)
			return err
		})
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}
