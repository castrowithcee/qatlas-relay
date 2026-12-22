package tui

import (
	"slices"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
)

const (
	fieldWant kit.FieldID = "want"
	fieldWhy  kit.FieldID = "why"
	fieldWhom kit.FieldID = "whom"

	whomOperator kit.ChoiceID = "operator"
)

// wantFields are the fields of an invitation for the access that is wanted with it.
func (m *model) wantFields() []kit.FormField {
	return []kit.FormField{
		{ID: fieldWant, Kind: kit.FieldText, Label: textInviteWant, Hint: textInviteWantHint},
		{ID: fieldWhy, Kind: kit.FieldText, Label: textRequestReasonField, Hint: textRequestReasonHint},
		{ID: fieldWhom, Kind: kit.FieldChoice, Label: textInviteWhom, Hint: textInviteWhomHint, Choices: m.receivers(),
			Value: kit.FormValue{Choice: whomOperator}},
	}
}

// receivers are whom the form of an invitation can ask for: the operator, then every member by its place in the list,
// which no name can collide with.
func (m *model) receivers() []kit.Choice {
	choices := []kit.Choice{{ID: whomOperator, Label: textInviteWhomOperator}}
	for i, o := range m.members.members {
		choices = append(choices, kit.Choice{ID: kit.ChoiceID(strconv.Itoa(i)), Text: foreign(o.Person, 24)})
	}
	return choices
}

// wanted are the requests of the form: one for each service between the commas, with the same reason and receiver.
func (m *model) wanted(values map[kit.FieldID]kit.FormValue, another bool) ([]server.InvitationRequest, *kit.FormProblem) {
	reason := strings.TrimSpace(values[fieldWhy].Text)
	var services []string
	for s := range strings.SplitSeq(values[fieldWant].Text, ",") {
		if s = strings.TrimSpace(s); s != "" {
			services = append(services, s)
		}
	}
	problem := func(field kit.FieldID, cause kit.TextID, args ...any) *kit.FormProblem {
		return &kit.FormProblem{Field: field, Cause: m.text.Lookup(cause, args...)}
	}
	whom := values[fieldWhom].Choice
	switch {
	case len(services) == 0 && (reason != "" || whom != whomOperator):
		return nil, problem(fieldWant, textRequestNoService)
	case len(services) == 0:
		return nil, nil
	case another:
		return nil, problem(fieldWant, textInviteWantAnother)
	case len(services) > server.MaxInvitationRequests:
		return nil, problem(fieldWant, textInviteWantMany, server.MaxInvitationRequests)
	}
	name := ""
	if whom == whomOperator {
		if !slices.ContainsFunc(m.members.members, func(o server.Member) bool { return o.Operator }) {
			return nil, problem(fieldWhom, textInviteNoOperator)
		}
	} else if i, err := strconv.Atoi(string(whom)); err == nil && i < len(m.members.members) {
		name = m.members.members[i].Person
	}
	var out []server.InvitationRequest
	for _, s := range services {
		out = append(out, server.InvitationRequest{For: name, Service: s, Reason: reason})
	}
	return out, nil
}

// markedWants names what the marked invitation asks for, below the sentence of the page.
func (m *model) markedWants() string {
	p := &m.members
	id, _ := p.open.Selected()
	i := slices.IndexFunc(p.invitations, func(i server.Invitation) bool { return strconv.FormatInt(i.ID, 10) == string(id) })
	if i < 0 || len(p.invitations[i].Requests) == 0 {
		return ""
	}
	text := "\n\n" + m.text.Lookup(textInviteWantsMarked)
	for _, q := range p.invitations[i].Requests {
		text += "\n  " + m.text.Lookup(textInviteWantLine, foreign(q.Service, 40), foreign(q.For, 24), foreign(q.Reason, 60))
	}
	return text
}
