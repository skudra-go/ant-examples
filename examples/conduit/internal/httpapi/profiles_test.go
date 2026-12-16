package httpapi_test

import (
	"net/http"
	"testing"
)

func TestProfiles(t *testing.T) {
	a := newAPI(t)
	ann := a.register("ann")
	a.register("bob")

	t.Run("answers 404 for a user that does not exist", func(t *testing.T) {
		a.request(http.MethodGet, "/api/profiles/nobody", "", nil).
			hasError(t, http.StatusNotFound, "profile", "not found")
	})

	t.Run("shows a profile to an anonymous caller", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/profiles/bob", "", nil).is(t, http.StatusOK)

		equal(t, "username", res.text("profile", "username"), "bob")
		equal(t, "following", res.at("profile", "following"), false)
		equal(t, "bio is null", res.at("profile", "bio"), nil)
		equal(t, "keys of profile", res.size("profile"), 4)
	})

	t.Run("following needs a token", func(t *testing.T) {
		a.request(http.MethodPost, "/api/profiles/bob/follow", "", nil).
			hasError(t, http.StatusUnauthorized, "token", "is missing")

		a.request(http.MethodDelete, "/api/profiles/bob/follow", "", nil).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("answers 404 when following a user that does not exist", func(t *testing.T) {
		a.request(http.MethodPost, "/api/profiles/nobody/follow", ann, nil).
			hasError(t, http.StatusNotFound, "profile", "not found")
	})

	t.Run("a user cannot follow themselves", func(t *testing.T) {
		a.request(http.MethodPost, "/api/profiles/ann/follow", ann, nil).
			hasError(t, http.StatusUnprocessableEntity, "profile", "can't follow yourself")
	})

	t.Run("follow and unfollow", func(t *testing.T) {
		res := a.request(http.MethodPost, "/api/profiles/bob/follow", ann, nil).is(t, http.StatusOK)
		equal(t, "following after follow", res.at("profile", "following"), true)

		// Following again is not an error, and not a second row.
		a.request(http.MethodPost, "/api/profiles/bob/follow", ann, nil).is(t, http.StatusOK)

		res = a.request(http.MethodGet, "/api/profiles/bob", ann, nil).is(t, http.StatusOK)
		equal(t, "following as ann", res.at("profile", "following"), true)

		res = a.request(http.MethodGet, "/api/profiles/bob", "", nil).is(t, http.StatusOK)
		equal(t, "following as anonymous", res.at("profile", "following"), false)

		res = a.request(http.MethodGet, "/api/profiles/ann", "", nil).is(t, http.StatusOK)
		equal(t, "bob does not follow ann", res.at("profile", "following"), false)

		res = a.request(http.MethodDelete, "/api/profiles/bob/follow", ann, nil).
			is(t, http.StatusOK)
		equal(t, "following after unfollow", res.at("profile", "following"), false)

		// Unfollowing a user that is not followed is not an error either.
		a.request(http.MethodDelete, "/api/profiles/bob/follow", ann, nil).is(t, http.StatusOK)
	})

	t.Run("answers 401 to a profile request with a bad token", func(t *testing.T) {
		a.request(http.MethodGet, "/api/profiles/bob", "garbage", nil).
			hasError(t, http.StatusUnauthorized, "token", "is invalid")
	})
}
