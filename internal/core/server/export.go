package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// MinPassword is the length of the shortest password of an export. Whoever has the file can try passwords at leisure.
const MinPassword = 12

// workFactor is what trying a password costs, as age has it by default. Only tests lower it.
var workFactor = 18

// exportFormat is the version of the archive. The database in it has the version of its own migrations, which bring an
// older one up to date.
const exportFormat = 1

// maxEntry bounds each file in an export, so a damaged one cannot fill the memory.
const maxEntry = 1 << 30

// The files in the archive, in this order.
const (
	entryAbout    = "export.json"
	entryDatabase = "state.db"
	entryLog      = "transitions.json"
)

// About says what an export holds. It has what the configuration says about the relay, but nothing about the machine.
type About struct {
	Format   int       `json:"format"`
	Release  string    `json:"release"` // of the server that made it
	Created  time.Time `json:"created"`
	Domain   string    `json:"domain,omitempty"`
	Relay    string    `json:"relay"`
	Operator string    `json:"operator"`
}

// Backup is the content of an export: the server with its key, members, groups and rights. It holds the private key, so
// it stays in the memory.
type Backup struct {
	About
	Key           protocol.PublicKey
	database, log []byte
}

// CheckPassword refuses a password that is too short for an export.
func CheckPassword(password string) error {
	if len([]rune(password)) < MinPassword {
		return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("the password has fewer than %d characters", MinPassword),
			NextStep: "Use a longer one. The file holds the key of the server."}
	}
	return nil
}

// Export returns the whole server, encrypted with password, while it runs.
func (s *Server) Export(ctx context.Context, password string) ([]byte, error) {
	if err := CheckPassword(password); err != nil {
		return nil, err
	}
	b, err := s.Backup()
	if err != nil {
		return nil, err
	}
	return b.seal(password)
}

// Backup returns the whole server as it is now, not encrypted.
func (s *Server) Backup() (b Backup, err error) {
	b = Backup{About: About{Format: exportFormat, Release: s.release, Created: time.Now().UTC().Truncate(time.Second),
		Domain: s.settings.Domain, Relay: s.settings.Relay, Operator: s.settings.Operator}, Key: s.settings.Key.Public()}
	b.database, b.log, err = s.store.Snapshot()
	return b, err
}

func (b Backup) seal(password string) ([]byte, error) {
	about, err := json.Marshal(b.About)
	if err != nil {
		return nil, err
	}
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return nil, err
	}
	recipient.SetWorkFactor(workFactor)
	var out bytes.Buffer
	sealed, err := age.Encrypt(&out, recipient)
	if err != nil {
		return nil, err
	}
	packed := gzip.NewWriter(sealed)
	archive := tar.NewWriter(packed)
	for _, f := range []struct {
		name string
		data []byte
	}{{entryAbout, about}, {entryDatabase, b.database}, {entryLog, b.log}} {
		if f.data == nil {
			continue
		}
		if err := archive.WriteHeader(&tar.Header{Name: f.name, Mode: 0o600, Size: int64(len(f.data))}); err != nil {
			return nil, err
		}
		if _, err := archive.Write(f.data); err != nil {
			return nil, err
		}
	}
	err = errors.Join(archive.Close(), packed.Close(), sealed.Close())
	return out.Bytes(), err
}

// OpenExport decrypts an export and checks that this release can go on with it. It changes nothing.
func OpenExport(ctx context.Context, r io.Reader, password string) (Backup, error) {
	damaged := func(cause error) error {
		return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("this is no complete export of a server: %v", cause),
			NextStep: "Copy the file again, or make a new export."}
	}
	identity, err := age.NewScryptIdentity(password)
	if err != nil {
		return Backup{}, &core.Error{Code: output.CodeUsage, Message: "the password is missing", NextStep: "Use the one that the export was made with."}
	}
	plain, err := age.Decrypt(r, identity)
	if _, wrong := errors.AsType[*age.NoIdentityMatchError](err); wrong {
		return Backup{}, &core.Error{Code: output.CodeInvalidRequest, Message: "the password does not open this export",
			NextStep: "Use the one that the export was made with."}
	}
	if err != nil {
		return Backup{}, damaged(err)
	}
	b, err := unpack(plain)
	if err != nil {
		return Backup{}, damaged(err)
	}
	if b.Format > exportFormat {
		return Backup{}, &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("the export comes from the newer release %s", b.Release),
			NextStep: "Update this qrelay first with: qrelay update"}
	}
	if b.Format < 1 || !protocol.ValidName(b.Relay) || !protocol.ValidName(b.Operator) || len(b.database) == 0 {
		return Backup{}, damaged(errors.New("a part is missing"))
	}
	return b, b.check(ctx)
}

func unpack(plain io.Reader) (Backup, error) {
	var b Backup
	packed, err := gzip.NewReader(plain)
	if err != nil {
		return b, err
	}
	archive := tar.NewReader(packed)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			// Only the end of the file proves that nothing was cut off.
			_, err = io.Copy(io.Discard, packed)
			return b, err
		}
		if err != nil {
			return b, err
		}
		data, err := io.ReadAll(io.LimitReader(archive, maxEntry+1))
		if err == nil && len(data) > maxEntry {
			err = errors.New("a file in it is too large")
		}
		if err != nil {
			return b, err
		}
		switch header.Name {
		case entryAbout:
			if err := json.Unmarshal(data, &b.About); err != nil {
				return b, err
			}
		case entryDatabase:
			b.database = data
		case entryLog:
			b.log = data
		}
	}
}

// check opens a copy of the database as the server will, which also brings it to the format of this release.
func (b *Backup) check(ctx context.Context) error {
	return b.Use(func(dir string) (err error) {
		store, err := state.OpenIn(dir, state.RoleServer)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, store.Close()) }()
		var key []byte
		if err := store.SQL().QueryRowContext(ctx, "SELECT key FROM server").Scan(&key); err != nil {
			return fmt.Errorf("read the key of the exported server: %w", err)
		}
		own, err := protocol.ParsePrivateKey(key)
		if err == nil {
			b.Key = own.Public()
		}
		return err
	})
}

// Use calls do with a folder that holds the state, which only the current user reads and which is gone afterwards.
func (b *Backup) Use(do func(dir string) error) (err error) {
	dir, err := os.MkdirTemp("", "qrelay-import-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err := state.Unpack(dir, b.database, b.log); err != nil {
		return err
	}
	return do(dir)
}

// WriteExport writes an export to a new file that only the current user reads.
func WriteExport(path string, export []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return &core.Error{Code: output.CodeInvalidRequest, Message: path + " exists already", NextStep: "Use another name."}
	}
	if err != nil {
		return err
	}
	_, err = f.Write(export)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// ReadExport opens the export in a file.
func ReadExport(ctx context.Context, path, password string) (Backup, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return Backup{}, err
	}
	defer f.Close()
	return OpenExport(ctx, f, password)
}
