//go:build unix

package proxy

import (
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

func runAs(cmd *exec.Cmd, p *Process) {
	if os.Geteuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: p.UID, Gid: p.GID}}
	}
}

func keepOwner(f *os.File, info fs.FileInfo) {
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		_ = f.Chown(int(s.Uid), int(s.Gid))
	}
}
