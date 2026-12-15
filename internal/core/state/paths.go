package state

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/sysservice"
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
	switch mode {
	case ModeUser:
		base, err := userDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, string(role))
	case ModeSystem:
		dir = systemDir(runtime.GOOS, role, os.Getenv("ProgramData"))
	default:
		return "", fmt.Errorf("unknown mode %q", mode)
	}
	return underRoot(dir)
}

// ConfigDir returns the folder with the configuration of a role, which a service only reads. Where the system has no
// folder of its own for it, it is the folder of the state.
func ConfigDir(role Role, mode Mode) (string, error) {
	if mode != ModeSystem || runtime.GOOS != "linux" {
		return Dir(role, mode)
	}
	if role == RoleServer {
		return underRoot(filepath.FromSlash(sysservice.ServicePaths(program, program+"-server").Config))
	}
	return underRoot(filepath.FromSlash(sysservice.InstallPaths(program).Config))
}

// systemDir returns the folder of a system service. Under Linux the roles are two services with their own
// users, so each has the state folder that systemd manages for its service.
func systemDir(goos string, role Role, programData string) string {
	switch goos {
	case "windows":
		if programData == "" {
			programData = `C:\ProgramData`
		}
		return filepath.Join(programData, program, string(role))
	case "darwin":
		return filepath.Join("/Library/Application Support", program, string(role))
	}
	if role == RoleServer {
		return filepath.FromSlash(sysservice.ServicePaths(program, program+"-server").State)
	}
	return filepath.FromSlash(sysservice.InstallPaths(program).State)
}
