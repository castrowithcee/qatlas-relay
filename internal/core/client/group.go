package client

import (
	"cmp"
	"slices"
	"strings"
)

// Person is somebody else whom this machine sees: the operator, or a person whom a right or a group connects with it.
type Person struct {
	Party
	Operator bool `json:"operator"` // runs the relay
}

// Group helps to choose persons. A right always goes to each of them, never to the group, so whoever joins it later
// has none.
type Group struct {
	Name string `json:"name"`
	// People are the persons in the group except the own one.
	People []Party `json:"people"`
}

func byName(a, b Party) int {
	return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Code, b.Code))
}

func (b *book) people() []Person {
	out := []Person{}
	for id := range b.members {
		if id != b.member {
			out = append(out, Person{b.person(id), id == b.operator})
		}
	}
	slices.SortFunc(out, func(x, y Person) int { return byName(x.Party, y.Party) })
	return out
}

func (b *book) choices() []Group {
	out := []Group{}
	for _, g := range b.groups {
		group := Group{Name: g.name, People: []Party{}}
		for _, id := range g.members {
			if _, seen := b.members[id]; seen && id != b.member {
				group.People = append(group.People, b.person(id))
			}
		}
		slices.SortFunc(group.People, byName)
		out = append(out, group)
	}
	slices.SortFunc(out, func(x, y Group) int { return strings.Compare(x.Name, y.Name) })
	return out
}
