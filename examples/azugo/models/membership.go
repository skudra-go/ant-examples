package models

import (
	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

// Membership puts a user on a project, once.
//
// Memberships are also written in bulk by InsertFrom, which maps only the columns
// it names. Role has a database default for that: a NOT NULL column with neither
// fails the whole statement.
type Membership struct {
	Base

	ProjectID uuid.UUID `json:"projectId"`
	UserID    uuid.UUID `json:"userId"`
	Role      string    `json:"role" ant:"default='member'"`

	Project *Project `json:"-"`
	User    *User    `json:"-"`
}

var Memberships = ant.Fields[Membership]()

func (Membership) Configure(b *ant.ModelBuilder[Membership]) {
	b.Index(&Memberships.ProjectID).And(&Memberships.UserID).Unique()
}
