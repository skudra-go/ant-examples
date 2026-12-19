// Command migrate is ant's migration tool for this module:
//
//	go run ./cmd/migrate diff add_bio   # writes migrations/versions/0002_add_bio.up.sql
//	go run ./cmd/migrate up             # applies what is pending
//	go run ./cmd/migrate check          # fails if a struct changed without a migration
//
// It connects with --dsn, DATABASE_URL, or the compose database.
package main

import (
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/database"
	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

func main() {
	migrate.Main[models.DB](
		postgres.Dialect,
		migrate.Config{
			Dir: "migrations",
			DSN: database.DefaultDSN,
		},
	)
}
