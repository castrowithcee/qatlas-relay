package state

import (
	"path/filepath"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/sysservice/winservice"
)

// UpdatesDir returns the folder with what is known about the updates of a program: the one of the system, whose folder
// only administrators change and everyone reads, or the one of the signed-in user.
func UpdatesDir(mode Mode) (string, error) {
	if mode == ModeUser {
		dir, err := UserDir()
		return filepath.Join(dir, "update"), err
	}
	dir := "/var/lib/" + program + "-update"
	switch runtime.GOOS {
	case "darwin":
		dir = "/var/db/" + program + "-update"
	case "windows":
		p, err := winservice.ServicePaths(program, "")
		if err != nil {
			return "", err
		}
		// Beside the program, because users cannot look into the folders of the service.
		dir = filepath.Join(filepath.Dir(p.Program), "update")
	}
	return underRoot(filepath.FromSlash(dir))
}
