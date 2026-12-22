package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

// requestFlag is one of the flags that describe the requests of an invitation. --ask starts a request, --for and
// --reason belong to the one before them, so no text needs a separator.
type requestFlag struct {
	list *[]server.InvitationRequest
	set  func(*server.InvitationRequest) *string // nil for --ask
}

func (requestFlag) String() string { return "" }
func (requestFlag) Type() string   { return "string" }

func (f requestFlag) Set(value string) error {
	switch {
	case value == "":
		return errors.New("it cannot be empty")
	case f.set == nil:
		*f.list = append(*f.list, server.InvitationRequest{Service: value})
		return nil
	case len(*f.list) == 0:
		return errors.New("it belongs to an --ask before it")
	}
	field := f.set(&(*f.list)[len(*f.list)-1])
	if *field != "" {
		return errors.New("it is given twice for one --ask")
	}
	*field = value
	return nil
}

func addRequestFlags(cmd *cobra.Command, list *[]server.InvitationRequest) {
	cmd.Flags().Var(requestFlag{list: list}, "ask", "A service to ask the new person for; may be repeated")
	cmd.Flags().Var(requestFlag{list, func(q *server.InvitationRequest) *string { return &q.For }}, "for",
		"The member who gets the right of the --ask before; default: the operator")
	cmd.Flags().Var(requestFlag{list, func(q *server.InvitationRequest) *string { return &q.Reason }}, "reason",
		"A short reason for the --ask before, which the person sees")
}

// nested keeps rows as a list for the formats that can hold one, and gives text to the others.
func nested(format output.Format, rows []output.Row, text string) any {
	if format == output.FormatJSON || format == output.FormatTOON {
		return rows
	}
	return text
}

func invitationRows(requests []server.InvitationRequest) []output.Row {
	rows := []output.Row{}
	for _, q := range requests {
		rows = append(rows, output.Row{"for": q.For, "service": q.Service, "reason": q.Reason})
	}
	return rows
}

// invitationRequests are the requests of an invitation on one line.
func invitationRequests(requests []server.InvitationRequest) string {
	var all []string
	for _, q := range requests {
		text := fmt.Sprintf("%q for %q", q.Service, q.For)
		if q.Reason != "" {
			text += fmt.Sprintf(" (%q)", q.Reason)
		}
		all = append(all, text)
	}
	return strings.Join(all, "; ")
}
