package parts_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/schema"
	"github.com/skudra-go/ant/schema/schematest"

	"github.com/skudra-go/ant-examples/dialect-parts/models"
	"github.com/skudra-go/ant-examples/dialect-parts/money"
	"github.com/skudra-go/ant-examples/dialect-parts/parts"
)

func dsn(t *testing.T) string {
	t.Helper()

	return "file:" + filepath.Join(t.TempDir(), "test.db") +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
}

func migrations(t *testing.T) *schema.Dialect {
	t.Helper()

	m, err := parts.Migrations()
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// The replaced parts pass the checks ant runs on its own dialects: each change
// a model goes through, from a new table to a column's new type, migrates and
// keeps its rows, and drift then finds nothing. SQLite has no sequences and
// keeps no comments, and the replaced parts change neither.
func TestMigrations(t *testing.T) {
	db, err := sql.Open("sqlite", dsn(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	schematest.Run(
		t,
		migrations(t),
		db,
		schematest.Lacks(schematest.Sequences),
		schematest.Ignores(schematest.Comments),
	)
}

// The models' tables: items, keyed by a UUID, is WITHOUT ROWID, and sales,
// keyed by an integer the database counts, keeps its rowid. A price is an
// integer column, and reads back as Money.
func TestModels(t *testing.T) {
	ctx := context.Background()
	m := migrations(t)

	file := dsn(t)

	db, err := ant.Open[models.DB](ctx, sqlite.Dialect, file, ant.WithMigrations(m))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	target, err := ant.SchemaOf[models.DB](sqlite.Dialect, ant.WithMigrations(m))
	if err != nil {
		t.Fatal(err)
	}

	plan, err := schema.Diff(&schema.Schema{}, target)
	if err != nil {
		t.Fatal(err)
	}

	script, err := schema.Script(m, plan)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`"price" integer NOT NULL`,
		") WITHOUT ROWID;",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("%q is not in:\n%s", want, script)
		}
	}

	if strings.Count(script, "WITHOUT ROWID") != 1 {
		t.Fatalf("only items is WITHOUT ROWID:\n%s", script)
	}

	if err := db.EnsureCreated(ctx); err != nil {
		t.Fatal(err)
	}

	lamp := &models.Item{Name: "Lamp", Price: money.Cents(2499)}
	if err := db.Items.Insert(ctx, lamp); err != nil {
		t.Fatal(err)
	}

	read, err := db.Items.Find(ctx, lamp.ID)
	if err != nil {
		t.Fatal(err)
	}

	if read.Price != lamp.Price {
		t.Fatalf("price %s, want %s", read.Price, lamp.Price)
	}

	t.Run("a table SQLite rebuilds stays WITHOUT ROWID", func(t *testing.T) {
		raw, err := sql.Open("sqlite", file)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { raw.Close() })

		// ALTER TABLE cannot make a column nullable, so SQLite rebuilds items.
		changed := target.Clone()
		changed.Table(schema.Ref{Name: "items"}).Column("name").Nullable = true

		plan, err := schema.Diff(target, changed)
		if err != nil {
			t.Fatal(err)
		}

		script, err := schema.Script(m, plan)
		if err != nil {
			t.Fatal(err)
		}

		if err := schematest.Apply(ctx, m, raw, script); err != nil {
			t.Fatalf("%v\n%s", err, script)
		}

		var definition string
		if err := raw.QueryRowContext(ctx, "SELECT sql FROM sqlite_master WHERE name = 'items'").
			Scan(&definition); err != nil {
			t.Fatal(err)
		}

		if !strings.HasSuffix(definition, "WITHOUT ROWID") {
			t.Fatalf("items is no longer WITHOUT ROWID:\n%s", definition)
		}

		if _, err := db.Items.Find(ctx, lamp.ID); err != nil {
			t.Fatalf("the row is gone: %v", err)
		}
	})
}
