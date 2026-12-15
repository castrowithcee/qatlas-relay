// Package busy lets an update wait for the streams of a role. The role holds a lock on a file in its state folder
// while at least one stream to a service runs. An update takes the same lock before it replaces the program and
// keeps it until the role runs again. The lock ends with its process, so a crash leaves nothing behind.
package busy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

const lockName = "streams.lock"

// Marker is the side of a role. It implements mux.Gate.
type Marker struct {
	mu      sync.Mutex
	file    *os.File
	streams int
}

// Open returns the marker of the role whose state is in dir.
func Open(dir string) (*Marker, error) {
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	return &Marker{file: f}, nil
}

// Enter counts a stream that begins. It returns false while an update is about to restart the role.
func (m *Marker) Enter() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.streams == 0 {
		if ok, err := tryLock(m.file); !ok || err != nil {
			return false
		}
	}
	m.streams++
	return true
}

// Leave counts a stream that ended.
func (m *Marker) Leave() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.streams--; m.streams == 0 {
		_ = unlock(m.file)
	}
}

// Close gives up the lock.
func (m *Marker) Close() error { return m.file.Close() }

// Hold keeps new streams away from the roles whose state is in dirs until release is called. It returns false if a
// stream runs through one of them.
//
// An update with administrator rights calls it for folders that a service without rights writes to. Therefore it
// only reads there, makes nothing and follows no link; whatever else the service puts in the place of the file only
// keeps the update waiting.
func Hold(dirs ...string) (release func(), ok bool) {
	var files []*os.File
	release = func() {
		for _, f := range files {
			_ = f.Close()
		}
	}
	for _, dir := range dirs {
		f, err := openExisting(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue // the role has not run yet
		}
		if err == nil {
			files = append(files, f)
			ok, err = tryLock(f)
		}
		if err != nil || !ok {
			release()
			return nil, false
		}
	}
	return release, true
}

func openExisting(dir string) (*os.File, error) {
	root, err := openFolder(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	before, err := root.Lstat(lockName)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || hasOtherNames(before) {
		return nil, errors.New("the lock is no file of its own")
	}
	f, err := root.OpenFile(lockName, os.O_RDONLY|nonBlocking, 0)
	if err != nil {
		return nil, err
	}
	if after, err := f.Stat(); err != nil || !os.SameFile(before, after) {
		_ = f.Close()
		return nil, errors.New("the lock was replaced")
	}
	return f, nil
}
