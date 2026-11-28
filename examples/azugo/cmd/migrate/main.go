// Command migrate manages the database schema. Run it with no arguments for help.
// In the repository it uses the migrations folder, and elsewhere the copy
// embedded in the binary. It reads the database from DATABASE_URL.
package main

import (
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant-examples/playground/migrations"
	"github.com/skudra-go/ant-examples/playground/models"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"
)

func main() {
	migrate.Main[models.DB](postgres.Dialect, migrate.Config{Embedded: migrations.Files})
}
