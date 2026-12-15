//go:build !windows

package service

import (
	"os"
	"os/exec"
)

// runElevated runs program as root. sudo asks for the password on the terminal. The output goes to standard error, as the
// standard output belongs to the command that the person gave.
func runElevated(program string, args ...string) error {
	if !isAdmin() {
		program, args = "sudo", append([]string{"--", program}, args...)
	}
	cmd := exec.Command(program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
	return cmd.Run()
}
