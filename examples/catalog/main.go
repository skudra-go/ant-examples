// Command catalog runs the same program on any database ant supports:
//
//	go run .                                  # SQLite, nothing to install
//	DATABASE=mysql DSN=... go run .           # or postgres, mariadb, sqlserver
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/skudra-go/ant-examples/examples/catalog/catalog"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	database := cmp.Or(os.Getenv("DATABASE"), "sqlite")

	dsn := cmp.Or(os.Getenv("DSN"), catalog.SQLiteDSN("catalog.db"))

	db, err := catalog.Open(ctx, database, dsn)
	if err != nil {
		return err
	}

	defer db.Close()

	tent := &catalog.Product{
		SKU:   "TENT-1",
		Name:  "Tent, 100% cotton",
		Cents: 18900,
		Reviews: []catalog.Review{
			{Stars: 5, Text: "Dry all week."},
			{Stars: 3, Text: "Heavy."},
		},
	}
	tent.Specs.V.Maker.Country = "LV"
	tent.Specs.V.Grams = 4200
	tent.Specs.V.Tags = []string{"outdoor", "sleep"}

	switch err := catalog.Add(ctx, db, tent); {
	case errors.Is(err, catalog.ErrSKUTaken):
		fmt.Println("Already there:", err)
	case err != nil:
		return err
	default:
		fmt.Println("Added", tent.Name)
	}

	found, err := catalog.Search(ctx, db, catalog.Filter{
		Text:    "100%",
		Country: "LV",
		Tag:     "outdoor",
	})
	if err != nil {
		return err
	}

	for _, p := range found {
		fmt.Printf(
			"%s: %s, %d g, %d reviews, from %s\n",
			p.SKU,
			p.Name,
			p.Specs.V.Grams,
			len(p.Reviews),
			database,
		)
	}

	return nil
}
