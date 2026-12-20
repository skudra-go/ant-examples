// Package antlaravel connects the ant ORM to a Laravel Go application. It is a
// proof of concept: a sketch of how an integration could look, not a product.
//
// Install it once, in bootstrap/app.go:
//
//	Packages: []laravel.Package{
//		antlaravel.New[models.AppDB](postgres.Dialect, ant.Files),
//	},
//
// A handler then reaches its request's ant session with DB, and fails with
// Fail so that ant's errors get the statuses Laravel users expect:
//
//	db := antlaravel.DB[models.AppDB](r)
//
//	post, err := antlaravel.FromRoute(r, db.Posts.Query(), "post")
//	if err != nil {
//		return web.Fail(err)
//	}
//
// Inside a db.Transaction, DB joins it: what ant writes commits and rolls back
// with what Laravel's models write.
package antlaravel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect"
	"github.com/skudra-go/ant/migrate"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

// Package installs ant in a Laravel application. It is also the service that
// DB finds through the context.
type Package[DB any] struct {
	dialect    dialect.Dialect
	migrations fs.FS
	options    []ant.Option

	// session gives each request, job attempt or command one ant session for
	// each pool it asks about.
	session func(context.Context, *sql.DB) (*DB, error)

	// joined gives each db.Transaction the request's session, running in it.
	joined func(context.Context, *db.DB) (*DB, error)

	mu    sync.Mutex
	roots map[*sql.DB]*DB
}

// New returns the package. migrations holds the files that ant's migrate diff
// wrote (see Migrations), or is nil. options are ant's, as ant.Open takes them.
func New[DB any](d dialect.Dialect, migrations fs.FS, options ...ant.Option) *Package[DB] {
	p := &Package[DB]{
		dialect:    d,
		migrations: migrations,
		options:    options,
		roots:      map[*sql.DB]*DB{},
	}

	p.session = laravel.OnceFor(func(ctx context.Context, pool *sql.DB) (*DB, error) {
		root, err := p.root(pool)
		if err != nil {
			return nil, err
		}

		return ant.Session(root), nil
	})

	p.joined = laravel.OnceFor(func(ctx context.Context, tx *db.DB) (*DB, error) {
		session, err := p.session(ctx, tx.Pool())
		if err != nil {
			return nil, err
		}

		return ant.UseExecutor(session, &transaction{outer: tx})
	})

	return p
}

// Register checks the models, so that a model ant cannot map stops the
// application at startup as ant.Open would, then adds ant's migrations and
// commands.
func (p *Package[DB]) Register(app *laravel.Registrar) error {
	if _, err := ant.SchemaOf[DB](p.dialect, p.options...); err != nil {
		return err
	}

	app.Services(p)

	app.Commands(
		&command[DB]{
			name:        "ant:diff",
			description: "Write a migration for what changed in ant's models",
			dialect:     p.dialect,
			options:     p.options,
		},
		&command[DB]{
			name:        "ant:check",
			description: "Fail if ant's models changed with no migration",
			dialect:     p.dialect,
			options:     p.options,
		},
	)

	if p.migrations == nil {
		return nil
	}

	migrations, err := Migrations(p.migrations)
	if err != nil {
		return err
	}

	app.Migrations(migrations...)

	return nil
}

// root returns the ant context on pool, made the first time it is asked for.
// It is never closed: closing it would close Laravel's pool.
func (p *Package[DB]) root(pool *sql.DB) (*DB, error) {
	if pool == nil {
		return nil, errors.New("antlaravel: the application has no database: set DATABASE_URL")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if root, ok := p.roots[pool]; ok {
		return root, nil
	}

	options := append([]ant.Option{ant.WithTracking(false)}, p.options...)

	root, err := ant.Wrap[DB](p.dialect, pool, options...)
	if err != nil {
		return nil, err
	}

	p.roots[pool] = root

	return root, nil
}

// DB returns the ant session of ctx's request, job attempt or command: the
// same one on every call, so that SaveChanges saves what the handler loaded.
// It runs on the pool of ctx's connection (db.Connection picks another), and
// inside the db.Transaction ctx is in, if any: pass the callback's ctx.
//
// Laravel ends that transaction, and ant does not see it roll back, so after a
// rollback load again what ant saved in it. A session serves one goroutine at a
// time, and r.Background work shares the request's, so give such work a session
// of its own with ant.Session.
func DB[DB any](ctx context.Context) *DB {
	p := laravel.ServicesOf[*Package[DB]](ctx)

	conn := db.From(ctx)

	var (
		session *DB
		err     error
	)

	if conn.InTransaction() {
		session, err = p.joined(ctx, conn)
	} else {
		session, err = p.session(ctx, conn.Pool())
	}

	if err != nil {
		// As laravel.ServicesOf does, panic on a setup mistake rather than make
		// every handler check for it.
		panic(err)
	}

	return session
}

// Fail is web.Fail for ant's errors.
func Fail(err error) *web.Response {
	return web.Fail(HTTPError(err))
}

// HTTPError gives an error from ant the status that Laravel gives the same
// failure from its own models, or a 409 for a write the database refused, and
// returns any other error as it is, which Laravel answers with a 500.
func HTTPError(err error) error {
	var status int

	switch {
	case errors.Is(err, ant.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ant.ErrPaging):
		status = http.StatusUnprocessableEntity
	case errors.Is(err, ant.ErrConcurrency),
		ant.IsUniqueViolation(err),
		ant.IsForeignKeyViolation(err):
		status = http.StatusConflict
	default:
		return err
	}

	return &web.Error{
		Status: status,
		Err:    err,
	}
}

// FromRoute is model.FromRoute for ant: it finds the row whose integer key the
// route parameter holds, through q, so q's includes and conditions apply. A
// parameter that is no key, and a key with no row, are a 404.
func FromRoute[T any](r *web.Request, q *ant.Query[T], param string) (*T, error) {
	key, err := strconv.ParseInt(r.PathValue(param), 10, 64)
	if err != nil {
		return nil, &web.Error{
			Status: http.StatusNotFound,
			Err:    fmt.Errorf("route parameter %s: %w", param, err),
		}
	}

	entity, err := q.Find(r, key)
	if err != nil {
		return nil, HTTPError(err)
	}

	return entity, nil
}

// Migrations turns the files that ant's migrate diff wrote into Laravel
// migrations, so that laravel migrate applies them with the application's own,
// migrate:status lists them, and the test database has their tables. ant's own
// history table stays empty.
//
// Name the files with migrate.Timestamped, as the ant:diff command does: a
// version such as 20261206150405 becomes the Laravel name
// 2026_12_06_150405_<name>, which sorts with make:migration's names.
// Repeatable migrations and -- ant: directives are refused, because a Laravel
// migration cannot rerun when its file changes or run outside a transaction
// on a file's say-so.
func Migrations(files fs.FS) ([]db.Migration, error) {
	list, err := migrate.FS(files).List(context.Background())
	if err != nil {
		return nil, err
	}

	migrations := make([]db.Migration, 0, len(list))

	for _, m := range list {
		if m.Kind != migrate.Versioned {
			return nil, fmt.Errorf(
				"antlaravel: %s: repeatable migrations are not supported",
				m.File,
			)
		}

		at, err := time.Parse("20060102150405", m.Version)
		if err != nil {
			return nil, fmt.Errorf(
				"antlaravel: %s: name it with migrate.Timestamped: %w",
				m.File,
				err,
			)
		}

		if strings.Contains(m.SQL, "-- ant:") {
			return nil, fmt.Errorf("antlaravel: %s: -- ant: directives are not supported", m.File)
		}

		script := m.SQL

		migrations = append(migrations, db.Migration{
			Name: at.Format("2006_01_02_150405") + "_" + m.Name,
			Run: func(ctx context.Context) error {
				_, err := db.Unprepared(ctx, script)

				return err
			},
		})
	}

	return migrations, nil
}
