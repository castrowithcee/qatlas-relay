package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const testPassword = "a long enough password"

func init() { workFactor = 10 }

func newExported(t *testing.T) *Server {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	settings, err := LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	settings.Domain, settings.Relay, settings.Operator = "relay.example", "Home", "Jörg"
	s := New(settings, store, "v0.1.0")
	ada, bob := admitted(t, s, "Ada"), admitted(t, s, "Bob")
	signed, err := protocol.SignGrant(protocol.Grant{ID: protocol.GrantID{1}, Owner: ada.Public().Machine(), Service: "ssh",
		Member: bob.Public().Member(), Created: 1}, ada)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := putGrant(t.Context(), store, ada.Public().Machine(), signed); err != nil {
		t.Fatal(err)
	}
	if err := saveServices(t.Context(), store, ada.Public().Machine(), []string{"ssh"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddGroup(t.Context(), Group{Name: "Family", Visible: true, People: []string{"Ada", "Bob"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOperator(t.Context(), "Ada"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Invite(t.Context(), Request{Person: "Eve"}); err != nil {
		t.Fatal(err)
	}
	if err := s.askAccess(t.Context(), &peer{id: bob.Public().Machine(), member: bob.Public().Member(), version: accessVersion},
		&protocol.AccessAsk{Access: protocol.AccessID{1}, Asked: ada.Public().Member(), For: bob.Public().Member(), Service: "web"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Invite(t.Context(), Request{Person: "Cleo", Requests: []InvitationRequest{{For: "Ada", Service: "ssh"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SQL().Exec("INSERT INTO removed (id) VALUES (x'01')"); err != nil {
		t.Fatal(err)
	}
	return s
}

func admitted(t *testing.T, s *Server, name string) protocol.PrivateKey {
	t.Helper()
	key, err := protocol.GenerateKey()
	if err == nil {
		err = Admit(t.Context(), s.store, key.Public(), name, "laptop")
	}
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// content is every row of every table, so a table that a later release adds counts as well.
func content(t *testing.T, store *state.Store) map[string]string {
	t.Helper()
	rows, err := store.SQL().Query("SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, name := range names {
		rows, err := store.SQL().Query("SELECT * FROM " + name + " ORDER BY 1, 2")
		if err != nil {
			rows, err = store.SQL().Query("SELECT * FROM " + name + " ORDER BY 1")
		}
		if err != nil {
			t.Fatal(err)
		}
		columns, _ := rows.Columns()
		for rows.Next() {
			values, into := make([]any, len(columns)), make([]any, len(columns))
			for i := range values {
				into[i] = &values[i]
			}
			if err := rows.Scan(into...); err != nil {
				t.Fatal(err)
			}
			out[name] += fmt.Sprintln(values...)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func sameContent(t *testing.T, store, as *state.Store) {
	t.Helper()
	want, got := content(t, as), content(t, store)
	for name, rows := range want {
		if got[name] != rows {
			t.Errorf("%s: got %q, want %q", name, got[name], rows)
		}
		if rows == "" {
			t.Errorf("the test has no row in %s", name)
		}
	}
}

func TestExportHoldsTheWholeServer(t *testing.T) {
	s := newExported(t)
	log := filepath.Join(s.store.Dir(), "transitions", "log.json")
	if err := errors.Join(os.MkdirAll(filepath.Dir(log), 0o700), os.WriteFile(log, []byte("{}"), 0o600)); err != nil {
		t.Fatal(err)
	}
	export, err := s.Export(t.Context(), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"Ada", "relay.example", testPassword, string(s.settings.Key.Encode()[2:])} {
		if bytes.Contains(export, []byte(secret)) {
			t.Errorf("the file shows %q", secret)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(s.store.Dir(), "snapshot-*")); len(left) != 0 {
		t.Errorf("a readable copy stays: %v", left)
	}

	b, err := OpenExport(t.Context(), bytes.NewReader(export), testPassword)
	if err != nil || b.Key != s.settings.Key.Public() || b.Domain != "relay.example" || b.Relay != "Home" || b.Operator != "Jörg" || b.Release != "v0.1.0" {
		t.Fatalf("got %+v, err %v", b.About, err)
	}
	var used string
	err = b.Use(func(dir string) error {
		used = dir
		store, err := state.OpenIn(dir, state.RoleServer)
		if err != nil {
			return err
		}
		defer store.Close()
		sameContent(t, store, s.store)
		_, err = os.Stat(filepath.Join(dir, "transitions", "log.json"))
		return err
	})
	if _, gone := os.Stat(used); err != nil || !os.IsNotExist(gone) {
		t.Fatalf("err %v, the folder is still there: %v", err, gone)
	}
}

func TestExportsThatDoNotOpen(t *testing.T) {
	s := newExported(t)
	_, err := s.Export(t.Context(), "too short")
	wantError(t, err, "fewer than 12")
	export, err := s.Export(t.Context(), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	open := func(b []byte, password string) error {
		_, err := OpenExport(context.Background(), bytes.NewReader(b), password)
		return err
	}
	wantError(t, open(export, "another long password"), "does not open")
	wantError(t, open(export, ""), "missing")
	wantError(t, open(export[:len(export)-20], testPassword), "no complete export")
	wantError(t, open([]byte("nothing"), testPassword), "no complete export")

	sealed := func(b Backup) []byte {
		out, err := b.seal(testPassword)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	about := About{Format: exportFormat, Release: "v9.0.0", Relay: "Home", Operator: "Ada"}
	wantError(t, open(sealed(Backup{About: about}), testPassword), "a part is missing")
	about.Format++
	wantError(t, open(sealed(Backup{About: about}), testPassword), "newer release v9.0.0")
	// The database of a client is no server.
	client, err := state.Open(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	database, _, err := client.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	about.Format = exportFormat
	if err := open(sealed(Backup{About: about, database: database}), testPassword); err == nil {
		t.Fatal("a client was taken for a server")
	}
}

func wantError(t *testing.T, err error, text string) {
	t.Helper()
	e, ok := errors.AsType[*core.Error](err)
	if !ok || !strings.Contains(e.Message, text) || e.NextStep == "" || e.Code == output.CodeRuntime {
		t.Fatalf("want %q, got %v", text, err)
	}
	if strings.Contains(err.Error(), testPassword) {
		t.Fatal("the error shows the password")
	}
}

func TestExportFileIsNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.export")
	if err := WriteExport(path, []byte("one")); err != nil {
		t.Fatal(err)
	}
	wantError(t, WriteExport(path, []byte("two")), "exists already")
	if b, err := os.ReadFile(path); err != nil || string(b) != "one" {
		t.Fatalf("got %q, err %v", b, err)
	}
}
