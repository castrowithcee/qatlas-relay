package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// maxGroups bounds the groups of a relay.
const maxGroups = 64

// Group sorts members of the relay. No right hangs on it.
type Group struct {
	Name string `json:"name"`
	// Visible says that the persons in the group see each other.
	Visible bool     `json:"visible"`
	People  []string `json:"people"`
}

// GroupChange says what changes in the group with the name Group.
type GroupChange struct {
	Group   string   `json:"group"`
	Name    string   `json:"name,omitempty"`    // the new name; empty keeps the old one
	Visible *bool    `json:"visible,omitempty"` // nil keeps it
	Add     []string `json:"add,omitempty"`     // persons who join it; being in it already is fine
	Remove  []string `json:"remove,omitempty"`  // persons who leave it
}

// Groups lists the groups and the persons in them by name.
func (s *Server) Groups(ctx context.Context) ([]Group, error) {
	return loadGroups(ctx, s.store.SQL(), "")
}

// loadGroups returns the group with the name, or all for an empty one.
func loadGroups(ctx context.Context, db querier, name string) ([]Group, error) {
	rows, err := db.QueryContext(ctx, `SELECT groups.name, groups.visible, members.name FROM groups
		LEFT JOIN group_members ON group_members.grp = groups.id LEFT JOIN members ON members.id = group_members.member
		WHERE ?1 = '' OR groups.name = ?1 ORDER BY groups.name, members.name`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		g := Group{People: []string{}}
		var person sql.NullString
		if err := rows.Scan(&g.Name, &g.Visible, &person); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Name != g.Name {
			out = append(out, g)
		}
		if person.Valid {
			last := &out[len(out)-1]
			last.People = append(last.People, person.String)
		}
	}
	return out, rows.Err()
}

// AddGroup makes a group.
func (s *Server) AddGroup(ctx context.Context, g Group) (Group, error) {
	g.Name = strings.TrimSpace(g.Name)
	return s.writeGroup(ctx, g.Name, func(tx state.Tx) error {
		if err := checkGroupName(ctx, tx, g.Name); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM groups").Scan(&count); err != nil {
			return err
		}
		if count >= maxGroups {
			return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("the relay has %d groups already, the most it can", count),
				NextStep: "Remove one first."}
		}
		var id protocol.GroupID
		_, _ = rand.Read(id[:]) // never fails
		if _, err := tx.ExecContext(ctx, "INSERT INTO groups (id, name, visible) VALUES (?, ?, ?)", id[:], g.Name, g.Visible); err != nil {
			return err
		}
		return fillGroup(ctx, tx, id[:], g.People, nil)
	})
}

// ChangeGroup changes a group. No right begins or ends with it.
func (s *Server) ChangeGroup(ctx context.Context, c GroupChange) (Group, error) {
	old, name := strings.TrimSpace(c.Group), strings.TrimSpace(c.Name)
	if name == "" {
		name = old
	}
	return s.writeGroup(ctx, name, func(tx state.Tx) error {
		id, err := findGroup(ctx, tx, old)
		if err != nil {
			return err
		}
		if name != old {
			if err := checkGroupName(ctx, tx, name); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE groups SET name = ?, visible = coalesce(?, visible) WHERE id = ?", name, c.Visible, id); err != nil {
			return err
		}
		return fillGroup(ctx, tx, id, c.Add, c.Remove)
	})
}

// RemoveGroup removes a group. The persons in it and their rights stay.
func (s *Server) RemoveGroup(ctx context.Context, name string) error {
	err := s.store.Write(ctx, func(tx state.Tx) error {
		id, err := findGroup(ctx, tx, strings.TrimSpace(name))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM groups WHERE id = ?", id)
		return err
	})
	if err == nil {
		s.announceAll()
	}
	return err
}

// writeGroup makes a change, tells everybody whom it may concern and returns the group that has the name then.
func (s *Server) writeGroup(ctx context.Context, name string, change func(state.Tx) error) (g Group, err error) {
	err = s.store.Write(ctx, func(tx state.Tx) error {
		if err := change(tx); err != nil {
			return err
		}
		list, err := loadGroups(ctx, tx, name)
		if err == nil {
			g = list[0]
		}
		return err
	})
	if err == nil {
		s.announceAll()
	}
	return g, err
}

func findGroup(ctx context.Context, tx state.Tx, name string) (id []byte, err error) {
	err = tx.QueryRowContext(ctx, "SELECT id FROM groups WHERE name = ?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no group has the name %q", name),
			NextStep: "See the groups with: qrelay group list"}
	}
	return id, err
}

func checkGroupName(ctx context.Context, tx state.Tx, name string) error {
	if !protocol.ValidName(name) {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "this is no name for a group",
			NextStep: fmt.Sprintf("Use a name of at most %d bytes without control characters.", protocol.MaxName)}
	}
	var taken bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM groups WHERE name = ?)", name).Scan(&taken)
	if err == nil && taken {
		err = &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("a group already has the name %q", name), NextStep: "Use another name."}
	}
	return err
}

// fillGroup lets persons into a group and out of it.
func fillGroup(ctx context.Context, tx state.Tx, group []byte, add, remove []string) error {
	for _, change := range []struct {
		people []string
		query  string
	}{
		{remove, "DELETE FROM group_members WHERE grp = ? AND member = ?"},
		{add, "INSERT OR IGNORE INTO group_members (grp, member) VALUES (?, ?)"},
	} {
		for _, person := range change.people {
			member, err := findPerson(ctx, tx, person)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, change.query, group, member); err != nil {
				return err
			}
		}
	}
	var size int
	err := tx.QueryRowContext(ctx, "SELECT count(*) FROM group_members WHERE grp = ?", group).Scan(&size)
	if err == nil && size > protocol.MaxGroupMembers {
		err = &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("a group holds at most %d persons", protocol.MaxGroupMembers),
			NextStep: "Use several groups."}
	}
	return err
}

// findPerson returns the ID of the member with the name.
func findPerson(ctx context.Context, tx state.Tx, name string) (id []byte, err error) {
	name = strings.TrimSpace(name)
	err = tx.QueryRowContext(ctx, "SELECT id FROM members WHERE name = ?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no member has the name %q", name),
			NextStep: "See the members with: qrelay member list"}
	}
	return id, err
}

// SetOperator says which member runs the relay, or with an empty name that none does. Every member sees this person,
// who sees everybody.
func (s *Server) SetOperator(ctx context.Context, person string) error {
	err := s.store.Write(ctx, func(tx state.Tx) error {
		var member []byte
		if person != "" {
			var err error
			if member, err = findPerson(ctx, tx, person); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE server SET operator_member = ?", member)
		return err
	})
	if err == nil {
		s.announceAll()
	}
	return err
}

// loadOperator returns the person that the operator is, or an empty ID.
func loadOperator(ctx context.Context, db querier) (id protocol.MemberID, err error) {
	var b []byte
	err = db.QueryRowContext(ctx, "SELECT operator_member FROM server").Scan(&b)
	copy(id[:], b)
	return id, err
}

// selectFellows selects the groups whose persons see each other and that the person ?1 is in.
const selectFellows = `SELECT group_members.grp FROM group_members JOIN groups ON groups.id = group_members.grp
	WHERE groups.visible AND group_members.member = ?1`

// loadSeen returns the persons that member sees without any right, without their machines: the operator, who sees
// everybody, and the persons in a group that lets them see each other.
func loadSeen(ctx context.Context, db querier, member protocol.MemberID) ([]person, error) {
	return loadNames(ctx, db, `SELECT root, name FROM members WHERE (SELECT operator_member FROM server) IN (id, ?1)
		OR id IN (SELECT member FROM group_members WHERE grp IN (`+selectFellows+`))`, member[:])
}

// loadNames returns the persons of a query for root and name, without their machines.
func loadNames(ctx context.Context, db querier, query string, args ...any) ([]person, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []person
	for rows.Next() {
		var p person
		var root []byte
		if err := rows.Scan(&root, &p.name); err != nil {
			return nil, err
		}
		if p.root, err = protocol.ParsePublicKey(root); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// groupNews are the groups that member may choose: those whose persons they see, for the operator all.
func groupNews(ctx context.Context, db querier, member protocol.MemberID) ([]news, error) {
	rows, err := db.QueryContext(ctx, `SELECT groups.id, groups.name, group_members.member FROM groups
		LEFT JOIN group_members ON group_members.grp = groups.id
		WHERE ?1 = (SELECT operator_member FROM server) OR groups.id IN (`+selectFellows+`)
		ORDER BY groups.id, group_members.member`, member[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []news
	var last *protocol.GroupSeen
	for rows.Next() {
		var id, in []byte
		var name string
		if err := rows.Scan(&id, &name, &in); err != nil {
			return nil, err
		}
		group := protocol.GroupID(id)
		if last == nil || last.Group != group {
			last = &protocol.GroupSeen{Group: group, Name: name}
			out = append(out, news{shortSubject(aGroup, group), last})
		}
		if in != nil {
			last.Members = append(last.Members, protocol.MemberID(in))
		}
	}
	return out, rows.Err()
}
