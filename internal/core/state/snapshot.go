package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

var transitionsLog = filepath.Join("transitions", "log.json")

// Snapshot returns a consistent copy of the database and the log of the transitions made, which is nil without any. The
// copy lies beside the database for a moment, where nobody else reads it.
func (s *Store) Snapshot() (database, log []byte, err error) {
	tmp, err := os.MkdirTemp(s.dir, "snapshot-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	path := filepath.Join(tmp, dbFile)
	if err := s.db.Backup(path); err != nil {
		return nil, nil, err
	}
	if database, err = os.ReadFile(path); err != nil {
		return nil, nil, err
	}
	log, err = os.ReadFile(filepath.Join(s.dir, transitionsLog))
	if errors.Is(err, fs.ErrNotExist) {
		return database, nil, nil
	}
	return database, log, err
}

// Unpack writes what Snapshot returned into the folder dir, which holds no state.
func Unpack(dir string, database, log []byte) error {
	if err := os.WriteFile(filepath.Join(dir, dbFile), database, 0o600); err != nil || log == nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(dir, filepath.Dir(transitionsLog)), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, transitionsLog), log, 0o600)
}
