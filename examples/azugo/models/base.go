package models

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant/ids"
)

// Base is embedded by every model. Its key is a uuid.UUID, a uuid column on
// PostgreSQL, and its BeforeInsert fills a zero key with a version 7 UUID, so no
// model needs a Configure for its key. CreatedAt and UpdatedAt are stamped by
// ant, by their names.
//
// The hook covers Insert, SaveChanges and Upsert. InsertMany and InsertFrom run
// no hooks: InsertMany refuses a zero key with ant.ErrZeroKey, and InsertFrom
// leaves the key to the column's default, so a model written that way needs one
// (see Membership). A model with a BeforeInsert of its own hides this one, and
// must call it (see User).
type Base struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// BeforeInsert gives a new row a version 7 UUID, unless it has a key already.
// Version 7 sorts by time, so new rows land at the end of the key's index.
func (b *Base) BeforeInsert(context.Context) error {
	if b.ID == uuid.Nil {
		b.ID = ids.UUIDv7[uuid.UUID]()
	}

	return nil
}
