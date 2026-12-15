package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice/winservice"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const adminStep = `Repeat the command in a terminal opened with "Run as administrator".`

// AsAdmin is the command line that starts program in a terminal of the administrator.
func AsAdmin(program string) string { return `"` + program + `"` }

func isAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func (h host) manager() manager { return services{h} }

// underManager runs the work of a service and tells the service control manager about it.
func underManager(_ context.Context, work func(context.Context) error) error {
	return winservice.Run(work)
}

// services manages the services under Windows.
type services struct{ host }

func (h services) usable() error { return nil }

func definition(role state.Role) winservice.Service {
	return winservice.Service{Program: program, Service: Name(role), Args: arguments(role)}
}

func (h services) program() string {
	p, err := winservice.ServicePaths(program, "")
	if err != nil {
		return ""
	}
	return p.Program
}

func (h services) install(ctx context.Context, role state.Role) (Installed, error) {
	own, err := h.executable()
	if err != nil {
		return Installed{}, err
	}
	p, err := winservice.ServicePaths(program, Name(role))
	if err != nil {
		return Installed{}, err
	}
	// Windows does not replace the program of a running service.
	if c := h.condition(ctx, role); c != NotInstalled {
		if err := checkOwn(role); err != nil {
			return Installed{}, err
		}
		if err := winservice.Stop(ctx, Name(role)); err != nil {
			return Installed{}, err
		}
	}
	if err := winservice.Install(ctx, definition(role), own); err != nil {
		return Installed{}, err
	}
	for _, e := range []localipc.ServiceEndpoint{h.endpoint(role), h.users()} {
		if err := h.ensureGroup(ctx, e.Group); err != nil {
			return Installed{}, err
		}
	}
	if h.beforeStart != nil {
		if err := h.beforeStart(); err != nil {
			return Installed{}, err
		}
	}
	err = restartOnFailure(role)
	if err == nil {
		err = winservice.Start(ctx, definition(role))
	}
	if err == nil {
		err = h.awaitRunning(ctx, role)
	}
	if err != nil {
		return Installed{}, setupFailed(role, err, "See its last error with: sc.exe query "+Name(role))
	}
	return Installed{State: p.State}, nil
}

// ensureGroup creates the local group with the name, if there is none.
func (h services) ensureGroup(ctx context.Context, name string) error {
	if _, err := h.groups(name); err == nil {
		return nil
	}
	_, err := h.run(ctx, filepath.Join(systemFolder(), "net.exe"), "localgroup", name, "/add")
	return err
}

// restartOnFailure makes Windows start the service again after a crash or an error, as systemd and launchd do.
func restartOnFailure(role state.Role) error {
	return withService(role, func(s *mgr.Service) error {
		const day = 24 * 60 * 60
		err := s.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: 5 * time.Second}}, day)
		if err == nil {
			err = s.SetRecoveryActionsOnNonCrashFailures(true)
		}
		if err != nil {
			return fmt.Errorf("set the restart after a failure: %w", err)
		}
		return nil
	})
}

// checkOwn refuses a service of someone else that has the same name.
func checkOwn(role state.Role) error {
	return withService(role, func(s *mgr.Service) error {
		c, err := s.Config()
		if err != nil {
			return err
		}
		return winservice.ValidateDefinition(winservice.Definition{BinaryPathName: c.BinaryPathName,
			ServiceStartName: c.ServiceStartName, StartType: c.StartType, ServiceType: c.ServiceType}, definition(role))
	})
}

func withService(role state.Role, do func(*mgr.Service) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name(role))
	if err != nil {
		return err
	}
	defer s.Close()
	return do(s)
}

func (h services) remove(ctx context.Context, role state.Role) (string, error) {
	p, err := winservice.ServicePaths(program, Name(role))
	if err != nil {
		return "", err
	}
	return p.State, winservice.Remove(ctx, definition(role))
}

// condition asks with the least rights, so everyone may ask.
func (h services) condition(_ context.Context, role state.Role) Condition {
	// The services of the system do not belong to another root.
	if h.root != "" {
		return NotInstalled
	}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return Unknown
	}
	defer windows.CloseServiceHandle(manager)
	name, err := windows.UTF16PtrFromString(Name(role))
	if err != nil {
		return Unknown
	}
	handle, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return NotInstalled
	}
	if err != nil {
		return Unknown
	}
	s := mgr.Service{Name: Name(role), Handle: handle}
	defer s.Close()
	status, err := s.Query()
	if err != nil {
		return Unknown
	}
	return windowsCondition(status)
}

func windowsCondition(s svc.Status) Condition {
	switch s.State {
	case svc.Running:
		return Running
	case svc.StartPending, svc.ContinuePending:
		return Starting
	case svc.Stopped:
		if s.Win32ExitCode != 0 && s.Win32ExitCode != uint32(windows.ERROR_SERVICE_NEVER_STARTED) {
			return Failed
		}
	}
	return Stopped
}

// companions is empty: the definition of the service is no file.
func (h services) companions(state.Role) []selfupdate.Companion { return nil }

func (h services) restart(ctx context.Context, role state.Role, result selfupdate.Result) error {
	if h.condition(ctx, role) == Stopped {
		return nil
	}
	return winservice.Restart(ctx, definition(role), result)
}
