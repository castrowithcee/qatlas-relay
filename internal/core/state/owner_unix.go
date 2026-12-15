//go:build !windows

package state

import (
	"os"
	"syscall"
)

// ownLikeFolder gives a file that root made to the owner of root's folder. Everyone else owns the file already.
func ownLikeFolder(root *os.Root, name string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	info, err := root.Stat(".")
	if err != nil {
		return err
	}
	owner := info.Sys().(*syscall.Stat_t)
	return root.Lchown(name, int(owner.Uid), int(owner.Gid))
}
