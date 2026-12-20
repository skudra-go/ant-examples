// Package catalog is a product catalog on ant. Nothing in it names a database: the
// same models, queries and writes run on all five that ant supports.
package catalog

import (
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/validate"
)

// Products and Reviews are the probes: &Products.Name is the name column.
var (
	Products = ant.Fields[Product]()
	Reviews  = ant.Fields[Review]()
)

// Product is something for sale.
type Product struct {
	ant.Base
	SKU     string `ant:"unique"`
	Name    string
	Cents   int64
	Specs   ant.JSON[Specs] // one JSON column: jsonb, json or text, by database
	Reviews []Review
}

// Specs differ from product to product, so they are one JSON document. The fields
// are still typed: &Products.Specs.V.Maker.Country is a path inside the document.
type Specs struct {
	Maker struct {
		Name    string `json:"name"`
		Country string `json:"country"`
	} `json:"maker"`
	Grams int      `json:"grams"`
	Tags  []string `json:"tags"`
}

// Review is a customer's opinion of a product.
type Review struct {
	ant.Base
	ProductID int64
	Stars     int
	Text      string
}

// Configure says what the struct cannot.
func (Product) Configure(b *ant.ModelBuilder[Product]) {
	b.Validate(&Products.SKU, validate.Required[string]())
	b.Validate(&Products.Name, validate.Required[string]())
	b.Validate(&Products.Cents, validate.Range[int64](0, 100_000_000))
}

// DB is the database.
type DB struct {
	ant.Context
	Products ant.Table[Product]
	Reviews  ant.Table[Review]
}
