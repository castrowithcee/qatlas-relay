package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Settings say who this server is and where it listens.
type Settings struct {
	Key      protocol.PrivateKey
	Relay    string // name of the relay
	Operator string // name of the person who runs it
	Listen   string // address of the listener
	// Proxies are the networks of the reverse proxy in front of the server. Only its word about the source of a
	// connection counts.
	Proxies []netip.Prefix
}

// defaults make a server that only this machine reaches, for a reverse proxy on it.
func defaults() Settings {
	return Settings{Relay: "Qatlas Relay", Operator: "Operator", Listen: "127.0.0.1:4480",
		Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}}
}

// LoadSettings returns the settings in store. The first call makes the key of the server.
func LoadSettings(ctx context.Context, store *state.Store) (Settings, error) {
	var out Settings
	err := store.Write(ctx, func(tx state.Tx) error {
		var err error
		out, err = readSettings(ctx, tx)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		out = defaults()
		if out.Key, err = protocol.GenerateKey(); err != nil {
			return err
		}
		return writeSettings(ctx, tx, out)
	})
	return out, err
}

// SaveSettings replaces the settings in store. They take effect with the next start.
func SaveSettings(ctx context.Context, store *state.Store, s Settings) error {
	return store.Write(ctx, func(tx state.Tx) error { return writeSettings(ctx, tx, s) })
}

func readSettings(ctx context.Context, tx state.Tx) (Settings, error) {
	var s Settings
	var key []byte
	var proxies string
	err := tx.QueryRowContext(ctx, "SELECT key, relay, operator, listen, proxies FROM server").
		Scan(&key, &s.Relay, &s.Operator, &s.Listen, &proxies)
	if err != nil {
		return s, err
	}
	if s.Key, err = protocol.ParsePrivateKey(key); err != nil {
		return s, err
	}
	for _, p := range strings.Fields(proxies) {
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			return s, err
		}
		s.Proxies = append(s.Proxies, prefix)
	}
	return s, nil
}

func writeSettings(ctx context.Context, tx state.Tx, s Settings) error {
	var proxies []string
	for _, p := range s.Proxies {
		proxies = append(proxies, p.String())
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO server (id, key, relay, operator, listen, proxies) VALUES (1, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET key = excluded.key, relay = excluded.relay, operator = excluded.operator,
		listen = excluded.listen, proxies = excluded.proxies`,
		s.Key.Encode(), s.Relay, s.Operator, s.Listen, strings.Join(proxies, " "))
	return err
}

// Machine is an admitted machine with the person it belongs to.
type Machine struct {
	Name       string
	Member     protocol.MemberID
	MemberName string
}

// Admit lets in the first machine of a new person.
func Admit(ctx context.Context, store *state.Store, key protocol.PublicKey, member, machine string) error {
	id, person := key.Machine(), key.Member()
	return store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO members (id, root, name) VALUES (?, ?, ?)", person[:], key.Encode(), member)
		if err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO machines (id, key, member, name) VALUES (?, ?, ?, ?)",
				id[:], key.Encode(), person[:], machine)
		}
		return err
	})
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
