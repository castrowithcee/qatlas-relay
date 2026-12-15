package state

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// movedFiles are what a role needs to go on in another folder. The second one holds changes that a role which was
// killed left out of its database. The log belongs to the database: it names the transitions that were made.
var movedFiles = []string{dbFile, dbFile + "-wal", transitionsLog}

const replacedPrefix = "replaced-"

// Copy copies the state of a role that does not run to the folder to, which must hold none. An administrator copies from
// and to folders of others, so it follows no link out of them, and the copies belong to the owner of their folder.
func Copy(from, to string) error {
	source, err := os.OpenRoot(from)
	if err != nil {
		return err
	}
	defer source.Close()
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	target, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer target.Close()
	for _, name := range movedFiles {
		err := copyFile(source, target, name)
		if errors.Is(err, fs.ErrNotExist) && name != dbFile {
			continue
		}
		if err != nil {
			return fmt.Errorf("copy %s from %s to %s: %w", name, from, to, err)
		}
	}
	return nil
}

func copyFile(source, target *os.Root, name string) error {
	before, err := source.Lstat(name)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() {
		return errors.New("it is no file")
	}
	in, err := source.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	if opened, err := in.Stat(); err != nil || !os.SameFile(before, opened) {
		return errors.Join(errors.New("it was replaced"), err)
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := target.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := ownLikeFolder(target, dir); err != nil {
			return err
		}
	}
	out, err := target.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	return ownLikeFolder(target, name)
}

// SetAside moves a state that an earlier role left in dir into a folder of its own there, because it holds the key of
// another machine. It returns the name of that folder for PutBack, or nothing where there was no state.
func SetAside(dir string) (aside string, err error) {
	root, names, err := contents(dir)
	if root == nil || err != nil {
		return "", err
	}
	defer root.Close()
	if _, err := root.Lstat(dbFile); err != nil {
		return "", eraseAll(root, names) // rests without a key
	}
	aside = replacedPrefix + time.Now().UTC().Format("20060102T150405.000000000")
	if err := root.Mkdir(aside, 0o700); err != nil {
		return "", err
	}
	err = ownLikeFolder(root, aside)
	for i := 0; err == nil && i < len(names); i++ {
		err = root.Rename(names[i], filepath.Join(aside, names[i]))
	}
	if err != nil {
		return "", errors.Join(err, bringBack(root, aside))
	}
	return aside, nil
}

func bringBack(root *os.Root, aside string) error {
	kept, err := fs.ReadDir(root.FS(), aside)
	for _, e := range kept {
		err = errors.Join(err, root.Rename(filepath.Join(aside, e.Name()), e.Name()))
	}
	return errors.Join(err, root.Remove(aside))
}

// PutBack deletes the state in dir and brings back what SetAside kept there as aside.
func PutBack(dir, aside string) error {
	if aside == "" {
		return Erase(dir)
	}
	root, names, err := contents(dir)
	if root == nil || err != nil {
		return err
	}
	defer root.Close()
	if err := eraseAll(root, names); err != nil {
		return err
	}
	return bringBack(root, aside)
}

// Erase deletes the state in dir and its backups, and then dir. What SetAside kept stays, and the folder with it. An empty
// folder that is closed to others would look like a role to them.
func Erase(dir string) error {
	root, names, err := contents(dir)
	if root == nil || err != nil {
		return err
	}
	kept, err := fs.Glob(root.FS(), replacedPrefix+"*")
	if err := errors.Join(err, eraseAll(root, names), root.Close()); err != nil || len(kept) > 0 {
		return err
	}
	return os.Remove(dir)
}

func eraseAll(root *os.Root, names []string) error {
	var errs []error
	for _, name := range names {
		errs = append(errs, root.RemoveAll(name))
	}
	return errors.Join(errs...)
}

// contents opens dir and lists what belongs to the state in it. The folder is nil where there is none.
func contents(dir string) (*os.Root, []string, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, nil, errors.Join(err, root.Close())
	}
	var names []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), replacedPrefix) {
			names = append(names, e.Name())
		}
	}
	return root, names, nil
}

// Exists reports whether dir holds the state of a role.
func Exists(dir string) (bool, error) {
	_, err := os.Lstat(filepath.Join(dir, dbFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// movedName marks a state whose role goes on in another folder. It matters only after a switch that was killed before it
// could delete the state.
const movedName = "moved"

// MarkMoved notes in dir that its role goes on with the state in to.
func MarkMoved(dir, to string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.RemoveAll(movedName); err != nil {
		return err
	}
	f, err := root.OpenFile(movedName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(to)
	return errors.Join(err, f.Close())
}

// MovedTo returns the folder that MarkMoved noted in dir, or nothing.
func MovedTo(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat(movedName)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("the mark in " + dir + " is no file")
	}
	b, err := root.ReadFile(movedName)
	return string(b), err
}

// UnmarkMoved takes MarkMoved back.
func UnmarkMoved(dir string) error {
	err := os.Remove(filepath.Join(dir, movedName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
