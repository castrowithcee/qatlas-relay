//go:build !windows

package update

import (
	"os"
	"syscall"
)

// canRestart says whether a role can go on as the program that replaced its own.
const canRestart = true

// restart goes on as the program at executable in the same process, so whoever started this one keeps it.
func restart(executable string) error {
	return syscall.Exec(executable, os.Args, os.Environ())
}
