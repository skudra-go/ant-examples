// Package fiber serves the shop with Fiber, which runs on fasthttp and not on
// net/http.
package fiber

import (
	"context"
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/routers/shop"
)

type api struct{ db *shop.DB }

// New returns the routes.
func New(db *shop.DB) *fiber.App {
	a := api{db}

	app := fiber.New(fiber.Config{ErrorHandler: fail})
	app.Use(deadline)
	app.Get("/books/:id", a.get)
	app.Post("/books", a.create)
	app.Put("/books/:id", a.replace)
	app.Patch("/books/:id", a.update)

	return app
}

// deadline gives every request a context that ends. fasthttp does not tell a handler
// that the client has left, so without one a slow query runs to its end.
func deadline(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()

	c.SetContext(ctx)

	return c.Next()
}

func (a api) get(c fiber.Ctx) error {
	id, err := shop.ID(c.Params("id"))
	if err != nil {
		return err
	}

	book, err := a.db.Books.Find(c.Context(), id)
	if err != nil {
		return err
	}

	return c.JSON(book)
}

func (a api) create(c fiber.Ctx) error {
	var in shop.NewBook

	err := c.Bind().JSON(&in)
	if err != nil {
		return errors.Join(shop.ErrBadRequest, err)
	}

	book := &shop.Book{Title: in.Title, Slug: in.Slug, Stock: in.Stock}

	err = a.db.Books.Insert(c.Context(), book)
	if err != nil {
		return err
	}

	return c.Status(fiber.StatusCreated).JSON(book)
}

// replace writes the whole book. Update finds the row by the book's ID, writes every
// column, and returns ant.ErrNotFound if there is no such row, so nothing is read first.
func (a api) replace(c fiber.Ctx) error {
	id, err := shop.ID(c.Params("id"))
	if err != nil {
		return err
	}

	var in shop.NewBook

	err = c.Bind().JSON(&in)
	if err != nil {
		return errors.Join(shop.ErrBadRequest, err)
	}

	book := in.Book(id)

	err = a.db.Books.Update(c.Context(), book)
	if err != nil {
		return err
	}

	return c.JSON(book)
}

// update changes the fields that were sent. The session tracks the book it loads, so
// SaveChanges writes only the columns that changed.
func (a api) update(c fiber.Ctx) error {
	id, err := shop.ID(c.Params("id"))
	if err != nil {
		return err
	}

	var in shop.BookPatch

	err = c.Bind().JSON(&in)
	if err != nil {
		return errors.Join(shop.ErrBadRequest, err)
	}

	session := ant.Session(a.db)

	book, err := session.Books.Find(c.Context(), id)
	if err != nil {
		return err
	}

	in.Apply(book)

	err = session.SaveChanges(c.Context())
	if err != nil {
		return err
	}

	return c.JSON(book)
}

// fail answers every error a handler returned, Fiber's own included.
func fail(c fiber.Ctx, err error) error {
	status, message := shop.Status(err)

	if own, ok := errors.AsType[*fiber.Error](err); ok {
		status, message = own.Code, own.Message
	}

	return c.Status(status).JSON(fiber.Map{"error": message})
}
