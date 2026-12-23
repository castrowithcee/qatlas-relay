package state

import (
	"maps"
	"testing"
	"testing/fstest"
)

func TestInvitationsFromBeforeTheirRequestsStay(t *testing.T) {
	useRoot(t)
	dir := t.TempDir()
	before := roleMigrations(t, RoleServer)
	maps.DeleteFunc(before, func(name string, _ *fstest.MapFile) bool { return name >= "0010_invitation_requests.sql" })
	s, err := open(dir, RoleServer, before)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SQL().Exec("INSERT INTO invitations (hash, person, expires) VALUES (x'01', 'Ada', 2000000000)")
	if closed := s.Close(); err != nil || closed != nil {
		t.Fatal(err, closed)
	}
	if s, err = OpenIn(dir, RoleServer); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var invitations, requests int
	if err := s.SQL().QueryRow("SELECT (SELECT count(*) FROM invitations WHERE person = 'Ada'), (SELECT count(*) FROM invitation_requests)").
		Scan(&invitations, &requests); err != nil || invitations != 1 || requests != 0 {
		t.Fatalf("%d invitations, %d requests, err %v", invitations, requests, err)
	}
}
