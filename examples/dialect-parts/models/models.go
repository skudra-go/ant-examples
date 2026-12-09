// Package models holds the application's models.
package models

import (
	"github.com/google/uuid"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/ids"

	"github.com/skudra-go/ant-examples/dialect-parts/money"
)

// Item is something for sale. Its key is a UUIDv7, so its table is WITHOUT
// ROWID, and its price is Money, which the Types part gives a column.
type Item struct {
	ID    uuid.UUID
	Name  string
	Price money.Money
}

func (Item) Configure(b *ant.ModelBuilder[Item]) {
	ant.GenerateKey(b, &Items.ID, ids.UUIDv7[uuid.UUID])
}

// Items is Item's probe, for queries.
var Items = ant.Fields[Item]()

// Sale is one sale of an item. Its key is an integer the database counts, so
// its table keeps SQLite's rowid.
type Sale struct {
	ID     int64
	ItemID uuid.UUID
	Item   *Item
	Paid   money.Money
}

// Sales is Sale's probe, for queries.
var Sales = ant.Fields[Sale]()

// DB is the application's context.
type DB struct {
	ant.Context
	Items ant.Table[Item]
	Sales ant.Table[Sale]
}
