// Command after is the same service on ant, over a database/sql pool it shares with GORM.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	_ "github.com/glebarez/go-sqlite" // the "sqlite" driver GORM's glebarez/sqlite already brings

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
)

type User struct {
	ant.Base // ID, CreatedAt, UpdatedAt
	Name     string
	Age      int
}

type Post struct {
	ant.Base
	UserID int64
	Title  string
}

type AppDB struct {
	ant.Context
	Users ant.Table[User]
	Posts ant.Table[Post]
}

var (
	Users = ant.Fields[User]()
	Posts = ant.Fields[Post]()
)

// Response shapes, the same as in before/.
type userJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type postJSON struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
}

type patchUser struct {
	Name *string `json:"name"`
	Age  *int    `json:"age"`
}

// Plain SQL for now: ant migrations on SQLite are not covered here.
const tables = `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY,
	created_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL,
	name TEXT NOT NULL,
	age INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS posts (
	id INTEGER PRIMARY KEY,
	created_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL,
	user_id INTEGER NOT NULL REFERENCES users (id),
	title TEXT NOT NULL
)`

func dsn(path string) string {
	return "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
}

// wrap puts ant on a pool somebody else opened. GORM can run on the same pool.
func wrap(ctx context.Context, pool *sql.DB) (*AppDB, error) {
	db, err := ant.Wrap[AppDB](sqlite.Dialect, pool)
	if err != nil {
		return nil, err
	}

	if _, err := ant.Raw[any](db, tables).Exec(ctx); err != nil {
		return nil, err
	}

	return db, nil
}

// putUser is the whole user, as a PUT sends it.
type putUser struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type server struct {
	db *AppDB
}

func newHandler(db *AppDB) http.Handler {
	s := &server{db: db}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /users/{id}/posts", s.listPosts)
	mux.HandleFunc("PUT /users/{id}", s.putUser)
	mux.HandleFunc("PATCH /users/{id}", s.patchUser)

	return mux
}

func (s *server) listPosts(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}

	limit, offset, err := paging(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())

		return
	}

	// Reads need no session: the db from Open or Wrap does not track.
	_, err = s.db.Users.Find(r.Context(), id)
	if errors.Is(err, ant.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")

		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	posts, err := s.db.Posts.
		Where(ant.Eq(&Posts.UserID, id)).
		OrderByDesc(&Posts.CreatedAt).
		ThenByDesc(&Posts.ID).
		Limit(limit).
		Offset(offset).
		All(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	out := make([]postJSON, 0, len(posts))

	for _, p := range posts {
		out = append(out, postJSON{ID: p.ID, Title: p.Title, CreatedAt: p.CreatedAt})
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *server) putUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}

	var in putUser

	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")

		return
	}

	user := &User{Base: ant.Base{ID: id}, Name: in.Name, Age: in.Age}

	// Update writes the whole row, needs no session, and never inserts.
	err := s.db.Users.Update(r.Context(), user)
	if errors.Is(err, ant.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")

		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	writeJSON(w, http.StatusOK, userJSON{ID: user.ID, Name: user.Name, Age: user.Age})
}

func (s *server) patchUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}

	var in patchUser

	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")

		return
	}

	// A tracking session per request: load, change fields, SaveChanges.
	session := ant.Session(s.db)

	user, err := session.Users.Find(r.Context(), id)
	if errors.Is(err, ant.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")

		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	if in.Name != nil {
		user.Name = *in.Name
	}

	if in.Age != nil {
		user.Age = *in.Age
	}

	// SaveChanges writes the fields that changed, including one that became 0.
	if err := session.SaveChanges(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	writeJSON(w, http.StatusOK, userJSON{ID: user.ID, Name: user.Name, Age: user.Age})
}

func main() {
	pool, err := sql.Open("sqlite", dsn("app.db"))
	if err != nil {
		log.Fatal(err)
	}

	defer pool.Close()

	db, err := wrap(context.Background(), pool)
	if err != nil {
		log.Fatal(err)
	}

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", newHandler(db)))
}
