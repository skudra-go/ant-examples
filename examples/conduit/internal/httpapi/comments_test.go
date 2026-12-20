package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
)

func commentBody(body string) map[string]any {
	return map[string]any{"comment": map[string]any{"body": body}}
}

func TestComments(t *testing.T) {
	a := newAPI(t)
	author := a.register("sue")
	reader := a.register("tom")
	slug := a.publish(author, "Talked About")

	comments := "/api/articles/" + slug + "/comments"

	t.Run("an article starts with no comments", func(t *testing.T) {
		res := a.request(http.MethodGet, comments, "", nil).is(t, http.StatusOK)

		equal(t, "comments", res.size("comments"), 0)
	})

	t.Run("answers 401 to a comment without a token", func(t *testing.T) {
		a.request(http.MethodPost, comments, "", commentBody("hi")).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("answers 404 for an article that does not exist", func(t *testing.T) {
		a.request(http.MethodPost, "/api/articles/no-such-article/comments", reader, commentBody("hi")).
			hasError(t, http.StatusNotFound, "article", "not found")

		a.request(http.MethodGet, "/api/articles/no-such-article/comments", "", nil).
			hasError(t, http.StatusNotFound, "article", "not found")
	})

	t.Run("rejects a blank comment", func(t *testing.T) {
		a.request(http.MethodPost, comments, reader, commentBody("  ")).
			hasError(t, http.StatusUnprocessableEntity, "body", "can't be blank")

		a.request(http.MethodPost, comments, reader, map[string]any{"body": "x"}).
			hasError(t, http.StatusUnprocessableEntity, "comment", "can't be blank")
	})

	t.Run("creates a comment", func(t *testing.T) {
		res := a.request(http.MethodPost, comments, reader, commentBody("Nice one")).
			is(t, http.StatusCreated)

		equal(t, "body", res.text("comment", "body"), "Nice one")
		equal(t, "author", res.text("comment", "author", "username"), "tom")
		equal(t, "id is set", res.number("comment", "id") > 0, true)
		equal(t, "keys of comment", res.size("comment"), 5)
		equal(t, "keys of author", res.size("comment", "author"), 4)
	})

	t.Run("lists comments oldest first, with their authors", func(t *testing.T) {
		a.request(http.MethodPost, comments, author, commentBody("Thanks")).
			is(t, http.StatusCreated)

		a.request(http.MethodPost, "/api/profiles/sue/follow", reader, nil).is(t, http.StatusOK)

		res := a.request(http.MethodGet, comments, reader, nil).is(t, http.StatusOK)

		equal(t, "comments", res.size("comments"), 2)
		equal(t, "first", res.text("comments", 0, "body"), "Nice one")
		equal(t, "second", res.text("comments", 1, "body"), "Thanks")
		equal(t, "tom follows sue", res.at("comments", 1, "author", "following"), true)
		equal(t, "tom does not follow himself", res.at("comments", 0, "author", "following"), false)
	})

	t.Run("answers 403 when deleting another user's comment", func(t *testing.T) {
		res := a.request(http.MethodGet, comments, "", nil).is(t, http.StatusOK)
		id := int(res.number("comments", 0, "id"))

		a.request(http.MethodDelete, fmt.Sprintf("%s/%d", comments, id), author, nil).
			hasError(t, http.StatusForbidden, "comment", "forbidden")
	})

	t.Run("answers 404 for a comment that does not exist", func(t *testing.T) {
		a.request(http.MethodDelete, comments+"/999999999", reader, nil).
			hasError(t, http.StatusNotFound, "comment", "not found")

		a.request(http.MethodDelete, comments+"/abc", reader, nil).
			hasError(t, http.StatusNotFound, "comment", "not found")
	})

	t.Run("answers 404 for a comment of another article", func(t *testing.T) {
		other := a.publish(author, "Elsewhere")
		res := a.request(http.MethodGet, comments, "", nil).is(t, http.StatusOK)
		id := int(res.number("comments", 0, "id"))

		a.request(http.MethodDelete, fmt.Sprintf("/api/articles/%s/comments/%d", other, id), reader, nil).
			hasError(t, http.StatusNotFound, "comment", "not found")
	})

	t.Run("answers 401 when deleting without a token", func(t *testing.T) {
		a.request(http.MethodDelete, comments+"/1", "", nil).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("deletes the author's own comment", func(t *testing.T) {
		res := a.request(http.MethodGet, comments, "", nil).is(t, http.StatusOK)
		id := int(res.number("comments", 0, "id"))
		path := fmt.Sprintf("%s/%d", comments, id)

		a.request(http.MethodDelete, path, reader, nil).is(t, http.StatusNoContent)

		a.request(http.MethodDelete, path, reader, nil).
			hasError(t, http.StatusNotFound, "comment", "not found")

		res = a.request(http.MethodGet, comments, "", nil).is(t, http.StatusOK)

		equal(t, "comments left", res.size("comments"), 1)
		equal(t, "the one left", res.text("comments", 0, "body"), "Thanks")
	})
}
