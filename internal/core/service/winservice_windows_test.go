package service

import (
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"

	"github.com/castrowithcee/qatlas-kit/sysservice/winservice"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestWindowsCondition(t *testing.T) {
	for _, c := range []struct {
		status svc.Status
		want   Condition
	}{
		{svc.Status{State: svc.Running}, Running},
		{svc.Status{State: svc.StartPending}, Starting},
		{svc.Status{State: svc.StopPending}, Stopped},
		{svc.Status{State: svc.Stopped}, Stopped},
		{svc.Status{State: svc.Stopped, Win32ExitCode: uint32(windows.ERROR_SERVICE_NEVER_STARTED)}, Stopped},
		{svc.Status{State: svc.Stopped, Win32ExitCode: uint32(windows.ERROR_PROCESS_ABORTED)}, Failed},
	} {
		if got := windowsCondition(c.status); got != c.want {
			t.Errorf("%+v: %s, want %s", c.status, got, c.want)
		}
	}
}

func TestDefinitionPassesTheRules(t *testing.T) {
	def, err := winservice.ServiceDefinition(definition(state.RoleClient))
	if err != nil {
		t.Fatal(err)
	}
	if err := winservice.ValidateDefinition(def, definition(state.RoleClient)); err != nil {
		t.Fatal(err)
	}
}
