package service

import (
	"context"
	"encoding/json"
	"net"
	"os/user"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// withoutAdmin returns the token of this process without the rights of an administrator, whoever runs the test.
func withoutAdmin(t *testing.T) windows.Token {
	t.Helper()
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	var own, less, token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, &own); err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	disabled := windows.SIDAndAttributes{Sid: admins}
	create := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")
	if ok, _, err := create.Call(uintptr(own), 0, 1, uintptr(unsafe.Pointer(&disabled)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&less))); ok == 0 {
		t.Fatal(err)
	}
	defer less.Close()
	if err := windows.DuplicateTokenEx(less, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &token); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = token.Close() })
	return token
}

// Only administrators and the members of the group get through, not even the account of the service itself.
func TestServicePipeRefusesOthers(t *testing.T) {
	token := withoutAdmin(t)
	for _, c := range []struct {
		group    string
		admitted bool
	}{{"S-1-5-32-545", true}, {"S-1-5-32-546", false}} { // the users and the guests of the machine
		h, me := ownChannelHost(t)
		group, err := user.LookupGroupId(c.group)
		if err != nil {
			t.Fatal(err)
		}
		e := h.endpoint(state.RoleClient)
		e.Group = group.Name
		l, err := control.Listen(e)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		served := make(chan error, 1)
		callers := make(chan string, 1)
		go func() {
			served <- control.Serve(ctx, l, control.Handlers{control.OpStatus: func(ctx context.Context, _ json.RawMessage) (any, error) {
				id, err := control.Caller(ctx)
				callers <- id
				return id, err
			}})
		}()
		dial := func(ctx context.Context) (net.Conn, error) {
			runtime.LockOSThread()
			if err := windows.SetThreadToken(nil, token); err != nil {
				runtime.UnlockOSThread()
				return nil, err
			}
			conn, err := control.DialService(state.RoleClient, e)(ctx)
			if windows.RevertToSelf() == nil {
				runtime.UnlockOSThread()
			}
			return conn, err
		}
		var id string
		err = control.Call(ctx, dial, control.OpStatus, nil, &id)
		if c.admitted && (err != nil || id != me.Uid) {
			t.Errorf("a member of %s is refused: user %q, err %v", e.Group, id, err)
		}
		if !c.admitted && (err == nil || len(callers) != 0) {
			t.Errorf("somebody outside of %s is admitted, err %v", e.Group, err)
		}
		cancel()
		if err := <-served; err != nil {
			t.Error(err)
		}
	}
}
