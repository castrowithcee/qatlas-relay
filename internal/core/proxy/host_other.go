//go:build !unix

package proxy

import (
	"io/fs"
	"os"
	"os/exec"
)

// The server role exists only under Linux.

func runAs(*exec.Cmd, *Process) {}

func keepOwner(*os.File, fs.FileInfo) {}
