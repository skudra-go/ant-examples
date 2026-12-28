// Package gin serves the shop with Gin.
package gin

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/routers/shop"
)

type api struct{ db *shop.DB }

// New returns the routes.
func New(db *shop.DB) http.Handler {
	a := api{db}

	r := gin.New()
	r.Use(gin.Recovery(), errors)
	r.GET("/books/:id", a.get)
	r.POST("/books", a.create)
	r.PUT("/books/:id", a.replace)
	r.PATCH("/books/:id", a.update)

	return r
}

// errors answers the error a handler left in c with c.Error.
func errors(c *gin.Context) {
	c.Next()

	if err := c.Errors.Last(); err != nil {
		status, message := shop.Status(err)
		c.JSON(status, gin.H{"error": message})
	}
}

func (a api) get(c *gin.Context) {
	id, err := shop.ID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)

		return
	}

	// The request's context, not c: c is a context.Context too, but one that is
	// never canceled, so the query would go on after the client has left.
	book, err := a.db.Books.Find(c.Request.Context(), id)
	if err != nil {
		_ = c.Error(err)

		return
	}

	c.JSON(http.StatusOK, book)
}

func (a api) create(c *gin.Context) {
	var in shop.NewBook
	if c.ShouldBindJSON(&in) != nil {
		_ = c.Error(shop.ErrBadRequest)

		return
	}

	book := &shop.Book{Title: in.Title, Slug: in.Slug, Stock: in.Stock}

	err := a.db.Books.Insert(c.Request.Context(), book)
	if err != nil {
		_ = c.Error(err)

		return
	}

	c.JSON(http.StatusCreated, book)
}

// replace writes the whole book. Update finds the row by the book's ID, writes every
// column, and returns ant.ErrNotFound if there is no such row, so nothing is read first.
func (a api) replace(c *gin.Context) {
	id, err := shop.ID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)

		return
	}

	var in shop.NewBook
	if c.ShouldBindJSON(&in) != nil {
		_ = c.Error(shop.ErrBadRequest)

		return
	}

	book := in.Book(id)

	err = a.db.Books.Update(c.Request.Context(), book)
	if err != nil {
		_ = c.Error(err)

		return
	}

	c.JSON(http.StatusOK, book)
}

// update changes the fields that were sent. The session tracks the book it loads, so
// SaveChanges writes only the columns that changed.
func (a api) update(c *gin.Context) {
	ctx := c.Request.Context()

	id, err := shop.ID(c.Param("id"))
	if err != nil {
		_ = c.Error(err)

		return
	}

	var in shop.BookPatch
	if c.ShouldBindJSON(&in) != nil {
		_ = c.Error(shop.ErrBadRequest)

		return
	}

	session := ant.Session(a.db)

	book, err := session.Books.Find(ctx, id)
	if err != nil {
		_ = c.Error(err)

		return
	}

	in.Apply(book)

	err = session.SaveChanges(ctx)
	if err != nil {
		_ = c.Error(err)

		return
	}

	c.JSON(http.StatusOK, book)
}
