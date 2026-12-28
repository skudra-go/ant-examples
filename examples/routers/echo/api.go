// Package echo serves the shop with Echo.
package echo

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/routers/shop"
)

type api struct{ db *shop.DB }

// New returns the routes.
func New(db *shop.DB) http.Handler {
	a := api{db}

	e := echo.New()
	e.HTTPErrorHandler = fail
	e.GET("/books/:id", a.get)
	e.POST("/books", a.create)
	e.PUT("/books/:id", a.replace)
	e.PATCH("/books/:id", a.update)

	return e
}

func (a api) get(c *echo.Context) error {
	id, err := shop.ID(c.Param("id"))
	if err != nil {
		return err
	}

	book, err := a.db.Books.Find(c.Request().Context(), id)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, book)
}

func (a api) create(c *echo.Context) error {
	var in shop.NewBook

	err := c.Bind(&in)
	if err != nil {
		return err
	}

	book := &shop.Book{Title: in.Title, Slug: in.Slug, Stock: in.Stock}

	err = a.db.Books.Insert(c.Request().Context(), book)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, book)
}

// replace writes the whole book. Update finds the row by the book's ID, writes every
// column, and returns ant.ErrNotFound if there is no such row, so nothing is read first.
func (a api) replace(c *echo.Context) error {
	id, err := shop.ID(c.Param("id"))
	if err != nil {
		return err
	}

	var in shop.NewBook

	err = c.Bind(&in)
	if err != nil {
		return err
	}

	book := in.Book(id)

	err = a.db.Books.Update(c.Request().Context(), book)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, book)
}

// update changes the fields that were sent. The session tracks the book it loads, so
// SaveChanges writes only the columns that changed.
func (a api) update(c *echo.Context) error {
	ctx := c.Request().Context()

	id, err := shop.ID(c.Param("id"))
	if err != nil {
		return err
	}

	var in shop.BookPatch

	err = c.Bind(&in)
	if err != nil {
		return err
	}

	session := ant.Session(a.db)

	book, err := session.Books.Find(ctx, id)
	if err != nil {
		return err
	}

	in.Apply(book)

	err = session.SaveChanges(ctx)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, book)
}

// fail answers every error a handler returned, Echo's own included: a route that is
// not there, or a body it could not read.
func fail(c *echo.Context, err error) {
	status, message := shop.Status(err)

	var own echo.HTTPStatusCoder
	if errors.As(err, &own) {
		status, message = own.StatusCode(), http.StatusText(own.StatusCode())
	}

	_ = c.JSON(status, map[string]string{"error": message}) // the client is gone if this fails
}
