// Command dialect-parts is a SQLite shop whose migration support has two of
// its parts replaced. Run the migrations first:
//
//	go run ./cmd/migrate up
//	go run .
package main

import (
	"context"
	"fmt"
	"log"

	_ "modernc.org/sqlite"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"

	"github.com/skudra-go/ant-examples/dialect-parts/models"
	"github.com/skudra-go/ant-examples/dialect-parts/money"
	"github.com/skudra-go/ant-examples/dialect-parts/parts"
)

const dsn = "file:shop.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"

func main() {
	ctx := context.Background()

	m, err := parts.Migrations()
	if err != nil {
		log.Fatal(err)
	}

	db, err := ant.Open[models.DB](ctx, sqlite.Dialect, dsn, ant.WithMigrations(m))
	if err != nil {
		log.Fatal(err)
	}

	defer db.Close()

	lamp := &models.Item{
		Name:  "Lamp",
		Price: money.Cents(2499),
	}

	if err := db.Items.Insert(ctx, lamp); err != nil {
		log.Fatal(err)
	}

	if err := db.Sales.Insert(ctx, &models.Sale{ItemID: lamp.ID, Paid: lamp.Price}); err != nil {
		log.Fatal(err)
	}

	sales, err := db.Sales.
		Where(ant.Eq(&models.Sales.ItemID, lamp.ID)).
		IncludeOne(&models.Sales.Item).
		All(ctx)
	if err != nil {
		log.Fatal(err)
	}

	for _, sale := range sales {
		fmt.Printf("Sold %s for %s\n", sale.Item.Name, sale.Paid)
	}
}
