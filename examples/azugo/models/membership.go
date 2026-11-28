package models

import (
	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

// Membership puts a user on a project, once.
//
// Memberships are also written in bulk by InsertFrom, which runs no hooks, so
// Base's BeforeInsert doesn't fill their key there. The key gets a database
// default as well: Insert still sends the version 7 key the hook made, and
// InsertFrom leaves the column out, so PostgreSQL fills it with a version 4 UUID.
// Role has a default for the same reason: InsertFrom maps only the columns it
// names, and a NOT NULL column with no default fails the whole statement.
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
	b.Column(&Memberships.ID).Default("gen_random_uuid()")
	b.Index(&Memberships.ProjectID).And(&Memberships.UserID).Unique()
}
