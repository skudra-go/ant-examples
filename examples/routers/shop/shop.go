// Package shop is what the routers share: the model, the database, and the one
// function that turns an error into a status. Nothing in it knows about a router.
package shop

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	_ "modernc.org/sqlite" // the "sqlite" driver, in pure Go

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/validate"
)

// DB is the database. Open it once and give it to the router.
type DB struct {
	ant.Context
	Books ant.Table[Book]
}

// Book is a row of books.
type Book struct {
	ant.Base
	Title string `json:"title"`
	Slug  string `json:"slug"  ant:"unique"`
	Stock int    `json:"stock"`
}

// Configure checks a book before every write.
func (Book) Configure(b *ant.ModelBuilder[Book]) {
	b.Validate(&Books.Title, validate.Required[string]())
	b.Validate(&Books.Stock, validate.Range(0, 1_000_000))
}

// Books names the columns: &Books.Slug is books.slug.
var Books = ant.Fields[Book]()

// NewBook is what a client may send to add a book.
type NewBook struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
	Stock int    `json:"stock"`
}

// Book returns the book a client sent, with the ID from the path. It holds every
// field of the row, as a PUT does: one the client left out is empty.
func (n NewBook) Book(id int64) *Book {
	return &Book{
		Base:  ant.Base{ID: id},
		Title: n.Title,
		Slug:  n.Slug,
		Stock: n.Stock,
	}
}

// BookPatch is what a client may change. A nil field was not sent, so a stock of 0
// can be told from no stock at all.
type BookPatch struct {
	Title *string `json:"title"`
	Stock *int    `json:"stock"`
}

// Apply writes the fields that were sent to book.
func (p BookPatch) Apply(book *Book) {
	if p.Title != nil {
		book.Title = *p.Title
	}

	if p.Stock != nil {
		book.Stock = *p.Stock
	}
}

// ErrBadRequest marks a request that could not be read.
var ErrBadRequest = errors.New("bad request")

// ID reads a book's ID from a path.
func ID(text string) (int64, error) {
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, ErrBadRequest
	}

	return id, nil
}

// Status returns the status and the message that answer err. The message is never
// err's own, which can hold a value from the database.
func Status(err error) (int, string) {
	if errors.Is(err, ErrBadRequest) {
		return http.StatusBadRequest, "bad request"
	}

	switch ant.KindOf(err) {
	case ant.KindNotFound:
		return http.StatusNotFound, "not found"
	case ant.KindInvalid:
		return http.StatusUnprocessableEntity, "invalid"
	case ant.KindConflict:
		return http.StatusConflict, "already exists"
	case ant.KindRetry, ant.KindUnavailable:
		return http.StatusServiceUnavailable, "try again"
	case ant.KindCanceled:
		return 499, "" // the client stopped waiting
	}

	return http.StatusInternalServerError, "internal error"
}

// Open opens the SQLite database at path and creates the table if it is missing.
func Open(ctx context.Context, path string, options ...ant.Option) (*DB, error) {
	dsn := "file:" + path +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"

	db, err := ant.Open[DB](ctx, sqlite.Dialect, dsn, options...)
	if err != nil {
		return nil, err
	}

	err = db.EnsureCreated(ctx)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}

	return db, nil
}
