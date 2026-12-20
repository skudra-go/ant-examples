// Package parts changes two parts of SQLite's migration support, and keeps the
// other three.
//
//   - The DDL part writes a table whose key is not an integer WITHOUT ROWID,
//     which SQLite recommends for such a table: it stores the rows in the
//     key's order, with no second index from the key to a rowid. See
//     https://www.sqlite.org/withoutrowid.html.
//   - The Types part gives money.Money, a type of the application's, a column
//     type, so that no model has to name one.
//
// Give the result to ant.Open and to the migrate program with
// ant.WithMigrations.
package parts

import (
	"reflect"
	"strings"

	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/schema"

	"github.com/skudra-go/ant-examples/dialect-parts/money"
)

// Migrations returns SQLite's migration support with the two parts replaced.
func Migrations() (*schema.Dialect, error) {
	m, err := schema.Of(sqlite.Dialect)
	if err != nil {
		return nil, err
	}

	// Each part embeds the one it replaces, and overrides one method. The
	// other parts reach them through m: so the table SQLite rebuilds for a
	// change ALTER TABLE cannot make is created by this DDL too.
	m.DDL = ddl{m.DDL}
	m.Types = types{m.Types}

	return m, nil
}

// ddl writes WITHOUT ROWID after a table whose key is not an integer.
type ddl struct{ schema.DDL }

func (p ddl) Statements(d *schema.Dialect, c schema.Change) ([]string, error) {
	out, err := p.DDL.Statements(d, c)
	if err != nil {
		return nil, err
	}

	create, ok := c.(schema.CreateTable)
	if !ok || !withoutRowid(create.Table) {
		return out, nil
	}

	for i, statement := range out {
		if strings.HasPrefix(statement, "CREATE TABLE") {
			out[i] = statement + " WITHOUT ROWID"
		}
	}

	return out, nil
}

// withoutRowid reports a table with a key that is not one integer column. An
// INTEGER PRIMARY KEY is the rowid itself, and AUTOINCREMENT needs one.
func withoutRowid(t *schema.Table) bool {
	if t.PrimaryKey == nil {
		return false
	}

	if len(t.PrimaryKey.Columns) > 1 {
		return true
	}

	key := t.Column(t.PrimaryKey.Columns[0])

	return key != nil && !key.Identity && !strings.EqualFold(key.Type, "integer")
}

// types gives money.Money an integer column, of cents.
type types struct{ schema.Types }

func (p types) ColumnType(d *schema.Dialect, t reflect.Type, f schema.Facets) (string, bool) {
	if t == reflect.TypeFor[money.Money]() {
		return "integer", true
	}

	return p.Types.ColumnType(d, t, f)
}
