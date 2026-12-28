package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/skudra-go/ant"
)

// ErrSKUTaken is the answer to a second product with the same SKU.
var ErrSKUTaken = errors.New("a product with this SKU exists")

// Filter narrows a search. An empty field leaves it out.
type Filter struct {
	Text     string // anywhere in the name, as the customer typed it
	Country  string // where it is made
	Tag      string
	MaxGrams int
}

// Search returns matching products, lightest first, with their reviews. Three of
// the conditions and the order look inside the JSON column. Each is checked by the
// compiler: rename Specs.Grams and this function stops building.
func Search(ctx context.Context, db *DB, f Filter) ([]*Product, error) {
	type q = *ant.Query[Product]

	return db.Products.Query().
		When(f.Text != "", func(q q) q {
			// A % or _ in the text is that character, not a wildcard.
			return q.Where(ant.IContains(&Products.Name, f.Text))
		}).
		When(f.Country != "", func(q q) q {
			return q.Where(ant.Eq(&Products.Specs.V.Maker.Country, f.Country))
		}).
		When(f.Tag != "", func(q q) q {
			return q.Where(ant.JSONContains(&Products.Specs.V.Tags, []string{f.Tag}))
		}).
		When(f.MaxGrams > 0, func(q q) q {
			// Compared as numbers, so 900 is less than 1200.
			return q.Where(ant.Lte(&Products.Specs.V.Grams, f.MaxGrams))
		}).
		Include(&Products.Reviews). // one query for every product's reviews
		OrderBy(&Products.Specs.V.Grams).
		All(ctx)
}

// Add stores a product.
func Add(ctx context.Context, db *DB, p *Product) error {
	err := db.Products.Insert(ctx, p)
	if skuTaken(err) {
		return fmt.Errorf("%s: %w", p.SKU, ErrSKUTaken)
	}

	return err
}

// Replace writes the whole of p over the product with its ID, as an edit form sends
// it: zeros too, and the JSON document with them. It reads nothing first. A product
// that is not there is ant.ErrNotFound. The reviews are left as they are.
func Replace(ctx context.Context, db *DB, p *Product) error {
	err := db.Products.Update(ctx, p)
	if skuTaken(err) {
		return fmt.Errorf("%s: %w", p.SKU, ErrSKUTaken)
	}

	return err
}

// Import stores many products in one statement. It checks every product against the
// model's rules first, so a bad row refuses the import before anything is sent.
func Import(ctx context.Context, db *DB, products []*Product) error {
	_, err := db.Products.InsertMany(ctx, products)
	if skuTaken(err) {
		return ErrSKUTaken
	}

	return err
}

// skuTaken reports whether err is the unique SKU, and not some other constraint.
// SQLite doesn't name the constraint a write broke, but lists its columns.
func skuTaken(err error) bool {
	return ant.ConstraintName(err) == "products_sku_key" ||
		ant.IsUniqueViolation(err) && slices.Contains(ant.ConstraintColumns(err), "sku")
}
