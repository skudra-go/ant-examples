package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/starter/internal/models"
)

// newPost is what a client may set on a new post. Its user comes from the path.
type newPost struct {
	Title string `json:"title"`
}

// createPost answers POST /users/{id}/posts.
func createPost(w http.ResponseWriter, r *http.Request) {
	userID, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)

		return
	}

	var in newPost
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)

		return
	}

	db := Session(r.Context())

	// Without this check the insert fails on the foreign key, which
	// ant.KindOf calls a conflict, 409. A missing parent reads better as 404,
	// and wrapping ant.ErrNotFound gives that kind.
	exists, err := db.Users.Where(ant.Eq(&models.Users.ID, userID)).Exists(r.Context())
	if err != nil {
		writeError(w, r, err)

		return
	}

	if !exists {
		writeError(w, r, fmt.Errorf("user %d: %w", userID, ant.ErrNotFound))

		return
	}

	post := &models.Post{
		UserID: userID,
		Title:  strings.TrimSpace(in.Title),
	}

	if err := db.Posts.Insert(r.Context(), post); err != nil {
		writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusCreated, post)
}

// postChanges is what a client may change on a post. A field left out of the
// body is nil and stays as it is.
type postChanges struct {
	Title     *string `json:"title"`
	Published *bool   `json:"published"`
}

// updatePost answers PATCH /posts/{id}. The post is loaded through the
// request's session, which tracks it, so SaveChanges writes only the columns
// that changed:
//
//	UPDATE "posts" SET "published" = $1, "updated_at" = $2 WHERE "posts"."id" = $3
func updatePost(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)

		return
	}

	var in postChanges
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)

		return
	}

	session := Session(r.Context())

	post, err := session.Posts.Find(r.Context(), id)
	if err != nil {
		writeError(w, r, err)

		return
	}

	if in.Title != nil {
		post.Title = strings.TrimSpace(*in.Title)
	}

	if in.Published != nil {
		post.Published = *in.Published
	}

	if err := session.SaveChanges(r.Context()); err != nil {
		writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, post)
}
