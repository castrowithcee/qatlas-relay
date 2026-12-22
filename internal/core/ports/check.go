package ports

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
)

// Check asks whether the service behind the port number takes connections, with the rules of a connection of caller to
// that port. A caller who manages nothing learns nothing about where a port of another user leads that they may not use.
func (h *Host) Check(ctx context.Context, caller Caller, number int) (core.Check, error) {
	h.mu.Lock()
	stored, err := h.stored(ctx)
	h.mu.Unlock()
	if err != nil {
		return core.Check{}, err
	}
	denied := &core.Error{Code: output.CodePermission, Message: fmt.Sprintf("your user may not use port %d", number),
		NextStep: "Ask whoever manages this client to assign the right to your user."}
	i := slices.IndexFunc(stored, func(p Port) bool { return p.Number == number })
	switch {
	case i >= 0:
	case caller.Manages:
		return core.Check{}, &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("there is no port %d", number),
			NextStep: "See the ports with: qrelay port list"}
	default:
		return core.Check{}, denied
	}
	p, as := stored[i], ""
	if !caller.Manages {
		if as, err = h.Enter(p.User, caller.User); err != nil {
			return core.Check{}, err
		}
	}
	c := h.Client()
	if c == nil {
		return core.Check{}, &core.Error{Code: output.CodeInvalidRequest, Message: "this machine belongs to no relay",
			NextStep: "Join one with the command of an invitation."}
	}
	out, err := c.CheckAs(ctx, as, client.Destination{Service: p.Service, Person: p.PersonCode, Machine: p.MachineCode})
	var refused *core.Error
	if !caller.Manages && p.User != caller.User && errors.As(err, &refused) && refused.Code == output.CodePermission {
		err = denied
	}
	return out, err
}
