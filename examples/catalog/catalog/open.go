package catalog

import (
	"context"
	"fmt"

	_ "github.com/go-sql-driver/mysql"  // driver "mysql", for MySQL and MariaDB
	_ "github.com/jackc/pgx/v5/stdlib"  // driver "pgx"
	_ "github.com/microsoft/go-mssqldb" // driver "sqlserver"
	_ "modernc.org/sqlite"              // driver "sqlite", in pure Go

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect"
	"github.com/skudra-go/ant/dialect/mysql"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/dialect/sqlserver"
)

// dialects is all this program knows about which database it runs on. An
// application has one dialect and imports one driver.
var dialects = map[string]dialect.Dialect{
	"postgres":  postgres.Dialect,
	"mysql":     mysql.Dialect,
	"mariadb":   mysql.MariaDB,
	"sqlite":    sqlite.Dialect,
	"sqlserver": sqlserver.Dialect,
}

// Open connects to a database by name, and creates the tables that are missing.
// EnsureCreated suits a demo: an application keeps migrations, which ant writes
// for all five databases too.
func Open(ctx context.Context, database, dsn string) (*DB, error) {
	d, ok := dialects[database]
	if !ok {
		return nil, fmt.Errorf(
			"DATABASE is %q: want postgres, mysql, mariadb, sqlite or sqlserver",
			database,
		)
	}

	db, err := ant.Open[DB](ctx, d, dsn)
	if err != nil {
		return nil, err
	}

	if err := db.EnsureCreated(ctx); err != nil {
		_ = db.Close()

		return nil, err
	}

	return db, nil
}

// SQLiteDSN names an SQLite file, with the settings ant asks for and SQLite leaves
// off: foreign keys are checked, and concurrent writers wait for each other instead
// of failing.
func SQLiteDSN(path string) string {
	return "file:" + path +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
}
