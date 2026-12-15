// Package service runs a role as a service of the system: it sets the service up, removes it, reports its state
// and restarts it after an update. Only Linux with systemd is supported so far.
package service

import (
	"embed"
	"path"
	"path/filepath"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const program = "qrelay"

//go:embed units
var unitFiles embed.FS

// Name returns the name of the service of a role. Its user, its group and its folders have the same name.
func Name(role state.Role) string {
	if role == state.RoleServer {
		return program + "-server"
	}
	return program
}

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

// Units returns the unit files by their path in a release archive, from where an update replaces the installed ones.
func Units() (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, role := range roles {
		text, err := unit(role)
		if err != nil {
			return nil, err
		}
		files[sysservice.UnitEntry(Name(role))] = text
	}
	return files, nil
}

func supported() error {
	if runtime.GOOS != "linux" {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "a system service is supported only under Linux so far",
			NextStep: "Run qrelay under Linux."}
	}
	return nil
}

// paths are the places of the service on this host, below the root of h.
func (h host) paths(role state.Role) sysservice.Paths {
	p := sysservice.ServicePaths(program, Name(role))
	if h.root == "" {
		return p
	}
	under := func(s string) string { return filepath.Join(h.root, filepath.FromSlash(s)) }
	return sysservice.Paths{Program: under(p.Program), Unit: under(p.Unit), Config: under(p.Config), State: under(p.State)}
}
