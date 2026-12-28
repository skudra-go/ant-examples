// Package chi serves the shop with chi. Its handlers are net/http's, so only the
// path parameter differs.
package chi

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/routers/shop"
)

type api struct{ db *shop.DB }

// New returns the routes.
func New(db *shop.DB) http.Handler {
	a := api{db}

	r := chi.NewRouter()
	r.Get("/books/{id}", a.get)
	r.Post("/books", a.create)
	r.Put("/books/{id}", a.replace)
	r.Patch("/books/{id}", a.update)

	return r
}

func (a api) get(w http.ResponseWriter, r *http.Request) {
	id, err := shop.ID(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, err)

		return
	}

	book, err := a.db.Books.Find(r.Context(), id)
	if err != nil {
		fail(w, err)

		return
	}

	reply(w, http.StatusOK, book)
}

func (a api) create(w http.ResponseWriter, r *http.Request) {
	var in shop.NewBook
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, shop.ErrBadRequest)

		return
	}

	book := &shop.Book{Title: in.Title, Slug: in.Slug, Stock: in.Stock}

	err := a.db.Books.Insert(r.Context(), book)
	if err != nil {
		fail(w, err)

		return
	}

	reply(w, http.StatusCreated, book)
}

// replace writes the whole book. Update finds the row by the book's ID, writes every
// column, and returns ant.ErrNotFound if there is no such row, so nothing is read first.
func (a api) replace(w http.ResponseWriter, r *http.Request) {
	id, err := shop.ID(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, err)

		return
	}

	var in shop.NewBook
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, shop.ErrBadRequest)

		return
	}

	book := in.Book(id)

	err = a.db.Books.Update(r.Context(), book)
	if err != nil {
		fail(w, err)

		return
	}

	reply(w, http.StatusOK, book)
}

// update changes the fields that were sent. The session tracks the book it loads, so
// SaveChanges writes only the columns that changed.
func (a api) update(w http.ResponseWriter, r *http.Request) {
	id, err := shop.ID(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, err)

		return
	}

	var in shop.BookPatch
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, shop.ErrBadRequest)

		return
	}

	session := ant.Session(a.db)

	book, err := session.Books.Find(r.Context(), id)
	if err != nil {
		fail(w, err)

		return
	}

	in.Apply(book)

	err = session.SaveChanges(r.Context())
	if err != nil {
		fail(w, err)

		return
	}

	reply(w, http.StatusOK, book)
}

func fail(w http.ResponseWriter, err error) {
	status, message := shop.Status(err)
	reply(w, status, map[string]string{"error": message})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(body) // the client is gone if this fails
}
