// Package database opens ant with the settings this application wants and
// applies its migrations. The server, the restore command and the tests all go
// through it, so they see the same database the same way.
package database

import (
	"context"
	"fmt"

	// The application imports the driver, not ant.
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
	"github.com/skudra-go/ant-examples/examples/conduit/migrations"
)

// DefaultDSN is the PostgreSQL that docker-compose.yml starts.
const DefaultDSN = "postgres://conduit:conduit@127.0.0.1:15444/conduit?sslmode=disable"

// Open connects once for the whole process. The returned context does not
// track changes: share it between requests, and take ant.Session(db) per
// request for the parts that call SaveChanges.
func Open(ctx context.Context, dsn string) (*models.DB, error) {
	db, err := ant.Open[models.DB](
		ctx,
		postgres.Dialect,
		dsn,
		ant.WithInterceptor(statementLog{}),
	)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	return db, nil
}

// Migrate applies the migrations embedded in the binary that are not applied
// yet. They are plain SQL files, written by cmd/migrate diff.
func Migrate(ctx context.Context, db *models.DB) error {
	err := migrate.Up(ctx, db, migrate.Config{FS: migrations.Files})
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	return nil
}
