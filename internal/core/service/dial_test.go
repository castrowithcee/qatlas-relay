package service

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestManagedClient(t *testing.T) {
	role := func(r state.Role, mode state.Mode, a Access) RoleInfo {
		i := RoleInfo{Info: state.Info{Role: r, Mode: mode}, Access: a}
		if a == Denied {
			i.Err = &core.Error{Code: output.CodePermission, Message: "denied"}
		}
		return i
	}
	noChannel := role(state.RoleClient, state.ModeSystem, "")
	noChannel.Service = Running
	silent := role(state.RoleClient, state.ModeUser, "")
	silent.Service = Running
	server := role(state.RoleServer, state.ModeSystem, "")
	for _, c := range []struct {
		infos []RoleInfo
		want  state.Mode
		code  output.Code
	}{
		{nil, "", output.CodeUnreachable},
		{[]RoleInfo{silent}, "", output.CodeUnreachable},
		{[]RoleInfo{noChannel}, "", output.CodeInvalidRequest},
		{[]RoleInfo{role(state.RoleClient, state.ModeUser, Manage), noChannel}, state.ModeUser, ""},
		{[]RoleInfo{server, role(state.RoleClient, state.ModeUser, "")}, "", output.CodeUnreachable},
		{[]RoleInfo{role(state.RoleClient, state.ModeUser, ""), role(state.RoleClient, state.ModeSystem, Denied)}, "", output.CodePermission},
		{[]RoleInfo{role(state.RoleClient, state.ModeUser, Manage), role(state.RoleClient, state.ModeSystem, Denied), server}, state.ModeUser, ""},
		{[]RoleInfo{role(state.RoleClient, state.ModeUser, ""), role(state.RoleClient, state.ModeSystem, Manage)}, state.ModeSystem, ""},
		{[]RoleInfo{role(state.RoleClient, state.ModeUser, Manage), role(state.RoleClient, state.ModeSystem, Manage)}, "", output.CodeUsage},
	} {
		got, err := managed(c.infos, state.RoleClient)
		var e *core.Error
		if got != c.want || c.code == "" && err != nil || c.code != "" && (!errors.As(err, &e) || e.Code != c.code) {
			t.Errorf("%+v: got %q, err %v", c.infos, got, err)
		}
	}
}
