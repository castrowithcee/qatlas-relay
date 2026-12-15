//go:build !windows

package update

import (
	"context"
	"os"
	"syscall"
)

// canRestart says whether the client of the signed-in user can go on as the program that replaced its own.
func canRestart(context.Context) bool { return true }

// restart goes on as the program at executable in the same process, so whoever started this one keeps it.
func restart(_ context.Context, executable string) error {
	return syscall.Exec(executable, os.Args, os.Environ())
}
