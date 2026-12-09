// Command migrate writes and runs the example's migrations, with its own
// migration support:
//
//	go run ./cmd/migrate diff create_items
//	go run ./cmd/migrate up
package main

import (
	"log"

	_ "modernc.org/sqlite"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/migrate"

	"github.com/skudra-go/ant-examples/dialect-parts/models"
	"github.com/skudra-go/ant-examples/dialect-parts/parts"
)

func main() {
	m, err := parts.Migrations()
	if err != nil {
		log.Fatal(err)
	}

	migrate.Main[models.DB](
		sqlite.Dialect,
		migrate.Config{
			DSN: "file:shop.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate",
			// The same options the application opens with.
			Options: []ant.Option{ant.WithMigrations(m)},
		},
	)
}
