package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Settings say who this server is and how it is reached.
type Settings struct {
	Key protocol.PrivateKey
	Config
}

// LoadSettings returns the key in store, which the first call makes, and the configuration of the server.
func LoadSettings(ctx context.Context, store *state.Store, mode state.Mode) (Settings, error) {
	config, err := LoadConfig(mode)
	if err != nil {
		return Settings{}, err
	}
	out := Settings{Config: config}
	err = store.Write(ctx, func(tx state.Tx) error {
		var b []byte
		err := tx.QueryRowContext(ctx, "SELECT key FROM server").Scan(&b)
		if err == nil {
			out.Key, err = protocol.ParsePrivateKey(b)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if out.Key, err = protocol.GenerateKey(); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO server (id, key) VALUES (1, ?)", out.Key.Encode())
		return err
	})
	return out, err
}

// Machine is an admitted machine with the person it belongs to.
type Machine struct {
	Name       string
	Member     protocol.MemberID
	MemberName string
}

// confirmedFirst is the list of endorsements of the first machine of a person, which needs none.
const confirmedFirst = "[]"

// Admit lets in the first machine of a new person.
func Admit(ctx context.Context, store *state.Store, key protocol.PublicKey, member, machine string) error {
	return store.Write(ctx, func(tx state.Tx) error { return admit(ctx, tx, key, member, machine) })
}

func admit(ctx context.Context, tx state.Tx, key protocol.PublicKey, member, machine string) error {
	person := key.Member()
	_, err := tx.ExecContext(ctx, "INSERT INTO members (id, root, name) VALUES (?, ?, ?)", person[:], key.Encode(), member)
	if err != nil {
		return err
	}
	return addMachine(ctx, tx, key, person, machine, confirmedFirst)
}

// addMachine lets in a machine of a person. links is nil for one that waits for the confirmation of the person.
func addMachine(ctx context.Context, tx state.Tx, key protocol.PublicKey, person protocol.MemberID, name string, links any) error {
	id := key.Machine()
	_, err := tx.ExecContext(ctx, "INSERT INTO machines (id, key, member, name, links) VALUES (?, ?, ?, ?, ?)",
		id[:], key.Encode(), person[:], name, links)
	return err
}

// Admitted returns the machine with the given key, or false when the key is not admitted.
func Admitted(ctx context.Context, store *state.Store, key protocol.PublicKey) (Machine, bool, error) {
	id := key.Machine()
	var m Machine
	var member []byte
	err := store.SQL().QueryRowContext(ctx, `SELECT machines.name, members.id, members.name FROM machines
		JOIN members ON members.id = machines.member WHERE machines.id = ?`, id[:]).Scan(&m.Name, &member, &m.MemberName)
	if errors.Is(err, sql.ErrNoRows) {
		return Machine{}, false, nil
	}
	if err == nil && copy(m.Member[:], member) != len(m.Member) {
		err = fmt.Errorf("%w: id of a member", protocol.ErrMalformed)
	}
	return m, err == nil, err
}

// saveServices replaces the names of the services that a machine shares.
func saveServices(ctx context.Context, store *state.Store, machine protocol.MachineID, names []string) error {
	return store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM services WHERE machine = ?", machine[:])
		for _, name := range names {
			if err != nil {
				break
			}
			_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO services (machine, name) VALUES (?, ?)", machine[:], name)
		}
		return err
	})
}
