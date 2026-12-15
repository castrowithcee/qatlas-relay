package service

import (
	"errors"
	"fmt"
	"io/fs"

	"golang.org/x/sys/unix"
)

// accessListOpens reports whether an access list may let others change path. The group bits are its upper limit, so
// without them it opens nothing.
func accessListOpens(path string, mode fs.FileMode) (bool, error) {
	if mode&0o020 == 0 {
		return false, nil
	}
	_, err := unix.Lgetxattr(path, "system.posix_acl_access", nil)
	if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the access list of %s: %w", path, err)
	}
	return true, nil
}
