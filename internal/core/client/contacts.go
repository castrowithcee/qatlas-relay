package client

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Party is a person or a machine of one, with what tells them from an impostor.
type Party struct {
	// Name is the word of the server and empty as long as it said none.
	Name string `json:"name"`
	Code string `json:"code"` // security code
	// Compared says that the person here compared the code with the one the other side shows.
	Compared bool `json:"compared"`
	// Suspicious says that somebody else was known by this name before, and nobody compared the code since.
	Suspicious bool `json:"suspicious"`
}

// contact is a person or a machine that this machine remembers for good.
type contact struct {
	member   protocol.MemberID // the person; for a person itself the same as the ID
	compared bool
	names    []string // the latest last
}

type contacts map[[32]byte]contact

func loadContacts(ctx context.Context, store *state.Store) (contacts, error) {
	rows, err := store.SQL().QueryContext(ctx, `SELECT contacts.id, contacts.member, contacts.compared, coalesce(contact_names.name, '')
		FROM contacts LEFT JOIN contact_names ON contact_names.contact = contacts.id ORDER BY contact_names.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := contacts{}
	for rows.Next() {
		var b, member []byte
		var name string
		var id [32]byte
		var compared bool
		if err := rows.Scan(&b, &member, &compared, &name); err != nil {
			return nil, err
		}
		copy(id[:], b)
		c := out[id]
		c.compared = compared
		copy(c.member[:], member)
		if name != "" {
			c.names = append(c.names, name)
		}
		out[id] = c
	}
	return out, rows.Err()
}

// remember keeps a contact with its latest name, if that is known.
func remember(ctx context.Context, tx state.Tx, id [32]byte, member protocol.MemberID, name string) error {
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO contacts (id, member) VALUES (?, ?)", id[:], member[:]); err != nil || name == "" {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM contact_names WHERE contact = ? AND name = ?", id[:], name); err != nil {
		return err
	}
	// The default rowid is the highest one plus one, so the latest name comes last.
	_, err := tx.ExecContext(ctx, "INSERT INTO contact_names (contact, name) VALUES (?, ?)", id[:], name)
	return err
}

func (c contact) latest() string {
	if len(c.names) == 0 {
		return ""
	}
	return c.names[len(c.names)-1]
}

// book is what this machine knows about others: by the server and by itself.
type book struct {
	view
	contacts contacts
}

func (b *book) person(id protocol.MemberID) Party {
	return b.party(id, id, b.members[id].name, id.SecurityCode())
}

func (b *book) machine(id protocol.MachineID, member protocol.MemberID) Party {
	return b.party(id, member, b.machines[id].name, id.SecurityCode())
}

func (b *book) party(id [32]byte, member protocol.MemberID, name, code string) Party {
	known := b.contacts[id]
	if name == "" {
		name = known.latest()
	}
	p := Party{Name: name, Code: code, Compared: known.compared}
	p.Suspicious = !p.Compared && name != "" && b.another(id, member, name)
	return p
}

// another reports whether a different person had the name, or a different machine of the same person.
func (b *book) another(id [32]byte, member protocol.MemberID, name string) bool {
	isPerson := id == [32]byte(member)
	for other, c := range b.contacts {
		otherPerson := other == [32]byte(c.member)
		if other == id || isPerson != otherPerson || !isPerson && c.member != member {
			continue
		}
		for _, n := range c.names {
			if n == name {
				return true
			}
		}
	}
	return false
}
