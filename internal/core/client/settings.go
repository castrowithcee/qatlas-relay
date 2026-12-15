package client

import (
	"context"
	"database/sql"
	"errors"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Relay is the relay this machine belongs to.
type Relay struct {
	Address   string
	ServerKey protocol.PublicKey
	// Member is the person this machine belongs to, or empty as long as that is not proven.
	Member protocol.MemberID
}

// MachineKey returns the key of this machine. The first call makes it.
func MachineKey(ctx context.Context, store *state.Store) (protocol.PrivateKey, error) {
	var key protocol.PrivateKey
	err := store.Write(ctx, func(tx state.Tx) error {
		var b []byte
		err := tx.QueryRowContext(ctx, "SELECT key FROM machine").Scan(&b)
		if err == nil {
			key, err = protocol.ParsePrivateKey(b)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if key, err = protocol.GenerateKey(); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO machine (id, key) VALUES (1, ?)", key.Encode())
		return err
	})
	return key, err
}

// LoadRelay returns the relay in store, or false when this machine belongs to none yet.
func LoadRelay(ctx context.Context, store *state.Store) (Relay, bool, error) {
	var r Relay
	var key, member []byte
	err := store.SQL().QueryRowContext(ctx, "SELECT address, server_key, member FROM relay").Scan(&r.Address, &key, &member)
	copy(r.Member[:], member)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err == nil {
		r.ServerKey, err = protocol.ParsePublicKey(key)
	}
	return r, err == nil, err
}

// SaveRelay replaces the relay in store. It takes effect with the next start.
func SaveRelay(ctx context.Context, store *state.Store, r Relay) error {
	if err := protocol.CheckAddress(r.Address); err != nil {
		return err
	}
	var member []byte
	if r.Member != (protocol.MemberID{}) {
		member = r.Member[:]
	}
	return store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO relay (id, address, server_key, member) VALUES (1, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET address = excluded.address, server_key = excluded.server_key, member = excluded.member`,
			r.Address, r.ServerKey.Encode(), member)
		return err
	})
}
