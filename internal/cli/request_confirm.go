package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

// confirmation is what "request confirm" was called with.
type confirmation struct {
	id, service, target, forCode string
}

func newRequestConfirmCommand(program *cobracli.Program, dial finder) *cobra.Command {
	var in confirmation
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "confirm ID --service NAME",
		Short: "Give the right that a request asks for",
		Long: `Give the right that a request asks for, on the machine that shares the service.

You choose the service: --service names one that this machine shares. With
--target it is shared in the same step, as with "qrelay share add", and taken
back if the request cannot be confirmed. What the request calls the service never
chooses anything.

The right is for all machines of the person. The command shows who asks, who gets
the right, the service, this machine and the security code, and asks before it
gives anything. Where nobody can be asked, it needs --yes together with --for-code,
the security code that was shown, so nobody else can get the right in between.

  qrelay request confirm 1a2b3c4d --service ssh
  qrelay request confirm 1a2b3c4d --service web --target 8080`,
		Args: cobra.ExactArgs(1),
	}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		in.id = args[0]
		return runConfirm(c, program, gate, dial, in)
	}
	cmd.Flags().StringVar(&in.service, "service", "", "The service of this machine to give")
	cmd.Flags().StringVar(&in.target, "target", "", "Share the service first, with this target")
	cmd.Flags().StringVar(&in.forCode, "for-code", "", "The security code of who gets the right, as shown before")
	_ = cmd.MarkFlagRequired("service")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

// runConfirm shows what the request would open and gives the right once that is confirmed.
func runConfirm(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, dial finder, in confirmation) error {
	running, err := dial(c.Context())
	if err != nil {
		return failure(err)
	}
	request, preview, err := previewConfirmation(c.Context(), running, in)
	if err != nil {
		return failure(err)
	}
	code := cmp.Or(in.forCode, request.For.Code)
	unconfirmed := &kitcli.Failure{Code: output.CodeConfirmationRequired, Usage: true,
		Message:  "this request needs an explicit answer. It would open:\n" + preview,
		NextStep: "Compare the security code, then repeat this request with --for-code " + code + " --yes."}
	if in.forCode == "" && c.Flags().Changed("yes") {
		return unconfirmed
	}
	ran := false
	err = gate.Run(cobracli.Request{Question: preview + "\nGive this right?"}, func() error {
		ran = true
		right, err := giveRequested(c.Context(), running, client.ConfirmRequest{ID: request.ID, Service: in.service, For: code}, in.target)
		if err != nil {
			return failure(err)
		}
		return writeGivenRight(c.OutOrStdout(), program.Format(), right)
	})
	var refused *kitcli.Failure
	if !ran && errors.As(err, &refused) && refused.Code == output.CodeConfirmationRequired {
		return unconfirmed
	}
	return err
}

func giveRequested(ctx context.Context, running control.Dialer, r client.ConfirmRequest, target string) (client.Right, error) {
	if target == "" {
		return control.ConfirmAccess(ctx, running, r)
	}
	right, err := control.ConfirmAccessSharing(ctx, running, r, shares.Share{Target: target})
	var refused *core.Error
	if errors.As(err, &refused) && refused.Reason == string(shares.Powerful) {
		// Sharing such a socket has a question of its own, which the one about the request must not answer.
		refused.NextStep = fmt.Sprintf("Share it first with: qrelay share add %s %s\nThen confirm without --target.", r.Service, target)
	}
	return right, err
}

// previewConfirmation finds the request and says what confirming it would open.
func previewConfirmation(ctx context.Context, running control.Dialer, in confirmation) (client.AccessRequest, string, error) {
	r, err := askingRequest(ctx, running, in.id)
	if err != nil {
		return r, "", err
	}
	if in.forCode != "" && !protocol.SameCode(r.For.Code, in.forCode) {
		return r, "", &core.Error{Code: output.CodeInvalidRequest, Message: "the request is for somebody with another security code",
			NextStep: "Look at the request again and compare the code."}
	}
	service, err := offered(ctx, running, in.service, in.target)
	if err != nil {
		return r, "", err
	}
	var status control.Status
	if err := control.Call(ctx, running, control.OpStatus, nil, &status); err != nil {
		return r, "", err
	}
	machine := "this one"
	if i := slices.IndexFunc(status.Connection.Machines, func(m client.Machine) bool { return m.This }); i >= 0 {
		m := status.Connection.Machines[i]
		machine = m.Name + "  " + m.Code
	}
	who := func(p client.Party) string { return p.Name + "  " + p.Code + "  " + codeNote(p.Compared, p.Suspicious) }
	lines := []string{
		"  asked by:  " + who(r.Asker),
		"  right for: " + who(r.For) + ", from all their machines",
		"  service:   " + service,
		"  machine:   " + machine,
		fmt.Sprintf("  asked for: %q", r.Service),
	}
	if r.Reason != "" {
		lines = append(lines, fmt.Sprintf("  reason:    %q", r.Reason))
	}
	return r, strings.Join(lines, "\n"), nil
}

// askingRequest returns the request that id names and that this person can confirm. A fulfilled one can be confirmed
// again, after its report got lost.
func askingRequest(ctx context.Context, running control.Dialer, id string) (client.AccessRequest, error) {
	list, err := control.AccessRequests(ctx, running)
	if err != nil {
		return client.AccessRequest{}, err
	}
	var found []client.AccessRequest
	for _, r := range list {
		if r.Incoming && (r.State == "open" || r.State == "fulfilled") && len(id) >= len(shortID(r.ID)) &&
			strings.HasPrefix(r.ID, strings.ToLower(id)) {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		return client.AccessRequest{}, &core.Error{Code: output.CodeNotFound, Message: "there is no single open request with this ID that asks you",
			NextStep: "See the requests with: qrelay request list"}
	}
	return found[0], nil
}

// offered describes the service that would be opened.
func offered(ctx context.Context, running control.Dialer, name, target string) (string, error) {
	if target != "" {
		return fmt.Sprintf("%s, shared now with the target %s", name, target), nil
	}
	list, err := control.Shares(ctx, running)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(list, func(s shares.Share) bool { return s.Name == name })
	if i < 0 {
		return "", &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no service is shared as %q", name),
			NextStep: "Give its target with --target to share it, or see: qrelay share list"}
	}
	return name + " at " + list[i].Target, nil
}
