// Package service runs a role as a service: it sets the service up, removes it, reports its state and restarts it after
// an update. The client runs for the signed-in user or, like the server, as a service of the system. As that the client
// runs under systemd, under launchd and as a Windows service, the server only under systemd.
package service

import (
	"embed"
	"path"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sysservice"
	"github.com/castrowithcee/qatlas-kit/sysservice/launchd"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const program = "qrelay"

//go:embed units
var unitFiles embed.FS

// Name returns the name of the service of a role.
func Name(role state.Role) string { return state.ServiceName(role) }

// ParseRole returns the role named s.
func ParseRole(s string) (state.Role, error) {
	switch role := state.Role(s); role {
	case state.RoleClient, state.RoleServer:
		return role, nil
	}
	return "", &core.Error{Code: output.CodeUsage, Message: "unknown role \"" + s + "\"", NextStep: "Use client or server."}
}

// ParseMode returns the mode named s.
func ParseMode(s string) (state.Mode, error) {
	switch mode := state.Mode(s); mode {
	case state.ModeUser, state.ModeSystem:
		return mode, nil
	}
	return "", &core.Error{Code: output.CodeUsage, Message: "unknown mode \"" + s + "\"", NextStep: "Use user or system."}
}

// unit returns the unit file of a role.
func unit(role state.Role) ([]byte, error) {
	return unitFiles.ReadFile(path.Join("units", Name(role)+".service"))
}

// Units returns the files that define the services under Linux and macOS by their path in a release archive, from
// where an update replaces the installed ones.
func Units() (map[string][]byte, error) {
	plist, err := unitFiles.ReadFile("units/" + program + ".plist")
	if err != nil {
		return nil, err
	}
	files, err := updaterFiles()
	if err != nil {
		return nil, err
	}
	files[launchd.PlistEntry(program)] = plist
	for _, role := range roles {
		text, err := unit(role)
		if err != nil {
			return nil, err
		}
		files[sysservice.UnitEntry(Name(role))] = text
	}
	return files, nil
}

// Supported refuses a role that cannot run as a service on this system.
func Supported(role state.Role) error { return supported(runtime.GOOS, role) }

func supported(goos string, role state.Role) error {
	if role == state.RoleServer && goos != "linux" {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "the server role runs only under Linux",
			NextStep: "Set up the server on a machine with Linux."}
	}
	return nil
}

// arguments are what the service of a role passes to the program.
func arguments(role state.Role) []string { return []string{"service", "run", string(role)} }
