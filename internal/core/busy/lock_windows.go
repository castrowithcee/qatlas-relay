package busy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const nonBlocking = 0

func tryLock(f *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, new(windows.Overlapped))
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return false, nil
	}
	return err == nil, err
}

func unlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, new(windows.Overlapped))
}

// openFolder opens the state folder of a role. The service can also replace the folder above it, so neither may be a
// link or a junction.
func openFolder(dir string) (*os.Root, error) {
	parent := filepath.Dir(dir)
	root, err := os.OpenRoot(filepath.Dir(parent))
	for _, name := range []string{filepath.Base(parent), filepath.Base(dir)} {
		if err != nil {
			return nil, err
		}
		above := root
		root, err = openPlain(above, name)
		_ = above.Close()
	}
	return root, err
}

func openPlain(root *os.Root, name string) (*os.Root, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if before.Mode().Type() != fs.ModeDir {
		return nil, errors.New("the folder of the lock is a link")
	}
	folder, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if after, err := folder.Stat("."); err != nil || !os.SameFile(before, after) {
		_ = folder.Close()
		return nil, errors.New("the folder of the lock was replaced")
	}
	return folder, nil
}

// hasOtherNames is false because Windows links only a file that the service may write to.
func hasOtherNames(os.FileInfo) bool { return false }
