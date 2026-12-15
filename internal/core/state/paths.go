package state

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/sysservice"
	"github.com/castrowithcee/qatlas-kit/sysservice/launchd"
	"github.com/castrowithcee/qatlas-kit/sysservice/winservice"
)

// RootEnv names a folder that is prepended to every state path, for tests and scenarios.
const RootEnv = "QRELAY_ROOT"

const (
	program = "qrelay"
	dbFile  = "state.db"
)

// Role is one of the two roles a machine can have.
type Role string

const (
	RoleClient Role = "client"
	RoleServer Role = "server"
)

// Mode says on whose behalf a role runs on this machine.
type Mode string

const (
	// ModeUser runs for the signed-in user, without administrator rights.
	ModeUser Mode = "user"
	// ModeSystem runs as a service of the system under its own user.
	ModeSystem Mode = "system"
)

// UserDir returns the folder of the signed-in user that holds the state of the roles running for that user and
// the settings of the terminal interface.
func UserDir() (string, error) {
	dir, err := userDir()
	if err != nil {
		return "", err
	}
	return underRoot(dir)
}

func userDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".qatlas", "relay"), nil
}

// underRoot moves dir below the folder of RootEnv, if one is set.
func underRoot(dir string) (string, error) {
	root := os.Getenv(RootEnv)
	if root == "" {
		return dir, nil
	}
	return filepath.Abs(filepath.Join(root, dir[len(filepath.VolumeName(dir)):]))
}

// Dir returns the folder that holds the state of a role. Every role and mode has its own.
func Dir(role Role, mode Mode) (string, error) {
	if role != RoleClient && role != RoleServer {
		return "", fmt.Errorf("unknown role %q", role)
	}
	var dir string
	var err error
	switch mode {
	case ModeUser:
		dir, err = userDir()
		dir = filepath.Join(dir, string(role))
	case ModeSystem:
		dir, err = systemDir(runtime.GOOS, role)
	default:
		return "", fmt.Errorf("unknown mode %q", mode)
	}
	if err != nil {
		return "", err
	}
	return underRoot(dir)
}

// ConfigDir returns the folder with the configuration of a role, which a service only reads. Where the system has no
// folder of its own for it, it is the folder of the state.
func ConfigDir(role Role, mode Mode) (string, error) {
	if mode != ModeSystem || runtime.GOOS != "linux" {
		return Dir(role, mode)
	}
	return underRoot(filepath.FromSlash(sysservice.ServicePaths(program, ServiceName(role)).Config))
}

// ServiceName returns the name of the system service of a role. Its account and its folders are named after it.
func ServiceName(role Role) string {
	if role == RoleServer {
		return program + "-server"
	}
	return program
}

// systemDir returns the state folder of a system service. The roles are two services with their own accounts, so
// each has the folder that the kit gives its service.
func systemDir(goos string, role Role) (string, error) {
	name := ServiceName(role)
	switch goos {
	case "windows":
		p, err := winservice.ServicePaths(program, name)
		return p.State, err
	case "darwin":
		return filepath.FromSlash(launchd.ServicePaths(program, name).State), nil
	}
	return filepath.FromSlash(sysservice.ServicePaths(program, name).State), nil
}
