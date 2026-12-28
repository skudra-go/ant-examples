// Command before is a small JSON service on GORM: the starting point of the move to ant.
package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type User struct {
	ID        int64
	Name      string
	Age       int
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Post struct {
	ID        int64
	UserID    int64
	Title     string
	CreatedAt time.Time
}

// Response shapes, shared with after/ so both services answer with the same JSON.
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

// patchUser is the request body. Pointers tell "absent" from "0" and "".
type patchUser struct {
	Name *string `json:"name"`
	Age  *int    `json:"age"`
}

// putUser is the whole user, as a PUT sends it.
type putUser struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type server struct {
	db *gorm.DB
}

func newHandler(db *gorm.DB) http.Handler {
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

	db := s.db.WithContext(r.Context())

	var user User

	err = db.First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(w, http.StatusNotFound, "user not found")

		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	var posts []Post

	err = db.
		Where("user_id = ?", id).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Offset(offset).
		Find(&posts).Error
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

	user := User{ID: id, Name: in.Name, Age: in.Age}

	// Save updates the row, or inserts it when no row has this ID, so an unknown ID
	// is not a 404 here.
	if err := s.db.WithContext(r.Context()).Save(&user).Error; err != nil {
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

	db := s.db.WithContext(r.Context())

	var user User

	err := db.First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(w, http.StatusNotFound, "user not found")

		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	changes := User{}

	if in.Name != nil {
		changes.Name = *in.Name
	}

	if in.Age != nil {
		changes.Age = *in.Age
	}

	// Updates with a struct skips its zero fields: "age": 0 never reaches the database.
	if err := db.Model(&user).Updates(changes).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "database error")

		return
	}

	writeJSON(w, http.StatusOK, userJSON{ID: user.ID, Name: user.Name, Age: user.Age})
}

func main() {
	db, err := gorm.Open(sqlite.Open("app.db"), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	if err := db.AutoMigrate(&User{}, &Post{}); err != nil {
		log.Fatal(err)
	}

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", newHandler(db)))
}
