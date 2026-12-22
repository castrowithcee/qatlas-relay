package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/user"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
)

// listenUsers opens the channel for the users who do not manage the client.
func (h host) listenUsers() (net.Listener, error) {
	e := h.users()
	if h.goos != "linux" {
		return control.Listen(e)
	}
	// The folder comes from systemd, which knows only the group of the service itself.
	group, err := h.groups(e.Group)
	if err != nil {
		return nil, err
	}
	id, err := strconv.Atoi(group.Gid)
	if err != nil {
		return nil, err
	}
	if err := os.Chown(e.Dir, -1, id); err != nil {
		return nil, err
	}
	return control.Listen(e)
}

// usersHandlers answer the users who do not manage the client. They connect and check, also over ports, and
// nothing else.
func (h host) usersHandlers(m *membership) control.Handlers {
	handlers := control.Handlers{control.OpConnect: asking(m, func(c *client.Client, ctx context.Context, d client.Destination) (client.Service, error) {
		id, err := control.Caller(ctx)
		if err != nil {
			return client.Service{}, err
		}
		return c.ConnectAs(ctx, id, d)
	})}
	handlers[control.OpCheck] = asking(m, func(c *client.Client, ctx context.Context, d client.Destination) (core.Check, error) {
		id, err := control.Caller(ctx)
		if err != nil {
			return core.Check{}, err
		}
		return c.CheckAs(ctx, id, d)
	})
	h.handlePorts(handlers, m.ports, false)
	return handlers
}

// handleLocalUsers adds what managers do about the users of the machine to handlers.
func (h host) handleLocalUsers(handlers control.Handlers, m *membership) {
	handlers[control.OpAssign] = asking(m, func(c *client.Client, ctx context.Context, a control.Assignment) (client.LocalUser, error) {
		u, err := h.findUser(a.User)
		if err != nil {
			return client.LocalUser{}, &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("this machine has no user %q", a.User),
				NextStep: "Use the name with which the user signs in to this machine."}
		}
		return h.describe(client.LocalUser{ID: u.Uid, Name: u.Username}), c.Assign(ctx, a.Right, u.Uid)
	})
	handlers[control.OpUnassign] = asking(m, func(c *client.Client, ctx context.Context, a control.Assignment) (any, error) {
		id := a.User // of a user who does not exist any more
		if u, err := h.findUser(a.User); err == nil {
			id = u.Uid
		}
		return nil, c.Unassign(ctx, a.Right, id)
	})
	rights := handlers[control.OpRights]
	handlers[control.OpRights] = func(ctx context.Context, arguments json.RawMessage) (any, error) {
		result, err := rights(ctx, arguments)
		if list, ok := result.(client.Rights); ok && err == nil {
			for _, r := range list.Received {
				for i := range r.LocalUsers {
					r.LocalUsers[i] = h.describe(r.LocalUsers[i])
				}
			}
		}
		return result, err
	}
}

// refuseLocalUsers answers for a client of the signed-in user, which is for this user alone.
func refuseLocalUsers(handlers control.Handlers) {
	refuse := func(context.Context, json.RawMessage) (any, error) {
		return nil, &core.Error{Code: output.CodeInvalidRequest, Message: "this client works for the signed-in user alone",
			NextStep: "Assign rights where the client runs as a service of the system, see: qrelay service switch --help"}
	}
	handlers[control.OpAssign], handlers[control.OpUnassign] = refuse, refuse
}

// findUser returns the user with the name or the ID text.
func (h host) findUser(text string) (*user.User, error) {
	u, err := h.lookup(text)
	if err != nil {
		return h.lookupID(text)
	}
	return u, nil
}

// describe completes the user with the ID of l. The command to join is empty once the user is in the group.
func (h host) describe(l client.LocalUser) client.LocalUser {
	u, err := h.lookupID(l.ID)
	if err != nil {
		return l // the user is gone
	}
	l.Name, l.Join = u.Username, control.JoinUsersCommand(h.goos, u.Username)
	group, err := h.groups(control.UsersGroup)
	if err != nil {
		if h.goos == "windows" {
			return l // its command lines know no common way to join two commands
		}
		l.Join = "sudo qrelay service install client --mode system && " + l.Join
		return l
	}
	if ids, err := h.memberOf(u); err == nil && slices.Contains(ids, group.Gid) {
		l.Join = ""
	}
	return l
}
