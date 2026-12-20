package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/ids"
)

// Base is embedded by every model. Its key is a uuid.UUID, a uuid column on
// PostgreSQL. CreatedAt and UpdatedAt are stamped by ant, by their names.
type Base struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Bases is the probe for Base, which only Base's own Configure uses.
var Bases = ant.Fields[Base]()

// Configure gives every model that embeds Base a version 7 UUID for a key, filled
// in Go when it is zero. ant runs it on each of them, and a model's own Configure
// runs after it. Version 7 sorts by time, so new rows land at the end of the key's
// index.
//
// Insert, SaveChanges, Upsert and InsertMany all fill the key. InsertFrom copies
// rows inside the database, where no Go runs, so it maps the key to an expression
// (see services.ProjectService.AddEveryone).
func (Base) Configure(b *ant.ModelBuilder[Base]) {
	ant.GenerateKey(b, &Bases.ID, ids.UUIDv7[uuid.UUID])
}
