package state

import "testing"

func TestSharesOfTheStateBeforeSocketsStay(t *testing.T) {
	useRoot(t)
	dir := t.TempDir()
	before := roleMigrations(t, RoleClient)
	delete(before, "0007_sockets.sql")
	s, err := open(dir, RoleClient, before)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SQL().Exec("INSERT INTO shares (name, target) VALUES ('ssh', 'localhost:22')")
	if closed := s.Close(); err != nil || closed != nil {
		t.Fatal(err, closed)
	}
	if s, err = OpenIn(dir, RoleClient); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var target string
	var owner *int64
	var confirmed bool
	if err := s.SQL().QueryRow("SELECT target, owner, confirmed FROM shares WHERE name = 'ssh'").
		Scan(&target, &owner, &confirmed); err != nil || target != "localhost:22" || owner != nil || confirmed {
		t.Fatalf("target %q, owner %v, confirmed %v, err %v", target, owner, confirmed, err)
	}
}
