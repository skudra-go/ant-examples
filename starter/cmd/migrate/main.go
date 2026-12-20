// Command migrate manages the database schema. Run it with no arguments for
// its help:
//
//	go run ./cmd/migrate diff add_due_date   # write the SQL for what changed in the models
//	go run ./cmd/migrate up                  # apply what is pending
//	go run ./cmd/migrate status
//
// It connects with --dsn or DATABASE_URL. In the repository it reads and
// writes the migrations folder; built into the Docker image, where that folder
// is not on disk, it applies the copy embedded in the binary.
package main

import (
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"github.com/skudra-go/ant-examples/starter/internal/models"
	"github.com/skudra-go/ant-examples/starter/migrations"
)

func main() {
	migrate.Main[models.AppDB](postgres.Dialect, migrate.Config{Embedded: migrations.Files})
}
