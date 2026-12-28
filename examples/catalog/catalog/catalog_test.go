package catalog_test

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/anttest"

	"github.com/skudra-go/ant-examples/examples/catalog/catalog"
)

// open returns a database whose changes roll back when the test ends: a new SQLite
// file, or the one DATABASE and DSN name. It also fails a test that reads row by
// row, so an N+1 query shows up here and not in production.
func open(t *testing.T) *catalog.DB {
	t.Helper()

	database := cmp.Or(os.Getenv("DATABASE"), "sqlite")

	dsn := os.Getenv("DSN")

	if database == "sqlite" {
		dsn = catalog.SQLiteDSN(filepath.ToSlash(filepath.Join(t.TempDir(), "test.db")))
	}

	db, err := catalog.Open(t.Context(), database, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	tx := anttest.Isolate(t, db)

	// What go run . stored is out of the way for the test, and back after it.
	if _, err := tx.Reviews.AllRows().Delete(t.Context()); err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Products.AllRows().Delete(t.Context()); err != nil {
		t.Fatal(err)
	}

	return tx
}

func product(sku, name, country string, grams int, tags ...string) *catalog.Product {
	p := &catalog.Product{SKU: sku, Name: name, Cents: 1000}
	p.Specs.V.Maker.Country = country
	p.Specs.V.Grams = grams
	p.Specs.V.Tags = tags

	return p
}

func TestSearch(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	err := catalog.Import(ctx, db, []*catalog.Product{
		product("T-1", "Tent 100% cotton", "LV", 1200, "outdoor", "sleep"),
		product("T-2", "Tent 100 days", "LV", 900, "outdoor"),
		product("M-1", "Mug", "EE", 300, "kitchen", "outdoor"),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name   string
		filter catalog.Filter
		want   []string
	}{
		{"everything, lightest first", catalog.Filter{}, []string{"M-1", "T-2", "T-1"}},
		{"a percent sign is text", catalog.Filter{Text: "100% C"}, []string{"T-1"}},
		{"a nested field", catalog.Filter{Country: "LV"}, []string{"T-2", "T-1"}},
		{"a number, not text", catalog.Filter{MaxGrams: 1000}, []string{"M-1", "T-2"}},
		{"a tag", catalog.Filter{Tag: "sleep"}, []string{"T-1"}},
		{"together", catalog.Filter{Text: "tent", Tag: "outdoor", MaxGrams: 900}, []string{"T-2"}},
		{"nothing", catalog.Filter{Country: "FI"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			found, err := catalog.Search(ctx, db, test.filter)
			if err != nil {
				t.Fatal(err)
			}

			var got []string

			for _, p := range found {
				got = append(got, p.SKU)
			}

			if !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

// A page of products costs two queries, however many reviews it has. Load the
// reviews in a loop instead of with Include, and Isolate fails this test.
func TestSearchLoadsReviews(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	for i := range 20 {
		p := product(fmt.Sprintf("P-%d", i), "Product", "LV", i)
		p.Reviews = []catalog.Review{{Stars: 5, Text: "Good."}, {Stars: 3, Text: "Fine."}}

		if err := catalog.Add(ctx, db, p); err != nil {
			t.Fatal(err)
		}
	}

	found, err := catalog.Search(ctx, db, catalog.Filter{})
	if err != nil {
		t.Fatal(err)
	}

	if len(found) != 20 || len(found[19].Reviews) != 2 {
		t.Fatalf("found %d products, %d reviews on the last", len(found), len(found[19].Reviews))
	}
}

func TestTakenSKU(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	if err := catalog.Add(ctx, db, product("T-1", "Tent", "LV", 1)); err != nil {
		t.Fatal(err)
	}

	err := catalog.Add(ctx, db, product("T-1", "Another tent", "LV", 1))
	if !errors.Is(err, catalog.ErrSKUTaken) {
		t.Fatalf("second T-1: %v, want ErrSKUTaken", err)
	}
}

func TestReplace(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	tent := product("T-1", "Tent", "LV", 1200, "outdoor")
	tent.Reviews = []catalog.Review{{Stars: 5, Text: "Dry all week."}}

	if err := catalog.Add(ctx, db, tent); err != nil {
		t.Fatal(err)
	}

	if err := catalog.Add(ctx, db, product("M-1", "Mug", "EE", 300)); err != nil {
		t.Fatal(err)
	}

	// What a form sends: every field but the reviews, which it does not show.
	edited := product("T-1", "Tent for two", "EE", 0)
	edited.ID = tent.ID

	if err := catalog.Replace(ctx, db, edited); err != nil {
		t.Fatal(err)
	}

	got, err := db.Products.Include(&catalog.Products.Reviews).Find(ctx, tent.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "Tent for two" || got.Specs.V.Maker.Country != "EE" || got.Specs.V.Grams != 0 {
		t.Errorf("stored %+v", got)
	}

	if len(got.Reviews) != 1 {
		t.Errorf("%d reviews, want the 1 there was", len(got.Reviews))
	}

	edited.SKU = "M-1"

	if err := catalog.Replace(ctx, db, edited); !errors.Is(err, catalog.ErrSKUTaken) {
		t.Errorf("got %v, want ErrSKUTaken", err)
	}
}

func TestImportChecksEveryRow(t *testing.T) {
	db := open(t)
	ctx := t.Context()

	err := catalog.Import(ctx, db, []*catalog.Product{
		product("A", "Fine", "LV", 1),
		product("B", "", "LV", 1), // no name
	})

	var invalid *ant.ValidationError
	if !errors.As(err, &invalid) || invalid.Field != "Name" {
		t.Fatalf("import: %v, want a failed Name", err)
	}

	n, err := db.Products.Count(ctx)
	if err != nil || n != 0 {
		t.Fatalf("%d products stored, %v: want none", n, err)
	}
}
