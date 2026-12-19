package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func userBody(fields map[string]any) map[string]any {
	return map[string]any{"user": fields}
}

func TestRegister(t *testing.T) {
	t.Run("creates the user and returns a token", func(t *testing.T) {
		a := newAPI(t)

		res := a.request(http.MethodPost, "/api/users", "", userBody(map[string]any{
			"username": "ann",
			"email":    "Ann@Test.com",
			"password": "password123",
		})).is(t, http.StatusCreated)

		equal(t, "username", res.text("user", "username"), "ann")
		equal(t, "email is lower-cased", res.text("user", "email"), "ann@test.com")
		equal(t, "token is set", res.text("user", "token") != "", true)
		equal(t, "bio is null", res.at("user", "bio"), nil)
		equal(t, "keys of user", res.size("user"), 5)

		// The password is hashed, never stored or returned.
		equal(t, "password is not returned", res.at("user", "password"), nil)
		equal(t, "hash is not returned", res.at("user", "passwordHash"), nil)
	})

	cases := []struct {
		name   string
		fields map[string]any
		field  string
		want   string
	}{
		{
			"blank username",
			map[string]any{"username": "", "email": "x@test.com", "password": "password123"},
			"username",
			"can't be blank",
		},
		{
			"blank email",
			map[string]any{"username": "x", "email": "", "password": "password123"},
			"email",
			"can't be blank",
		},
		{
			"malformed email",
			map[string]any{"username": "x", "email": "x_not_an_email", "password": "password123"},
			"email",
			"is invalid",
		},
		{
			"blank password",
			map[string]any{"username": "x", "email": "x@test.com", "password": ""},
			"password",
			"can't be blank",
		},
		{
			"short password",
			map[string]any{"username": "x", "email": "x@test.com", "password": "short7c"},
			"password",
			"is too short (minimum is 8 characters)",
		},
		{
			"password bcrypt would cut off",
			map[string]any{
				"username": "x",
				"email":    "x@test.com",
				"password": strings.Repeat("a", 73),
			},
			"password",
			"is too long (maximum is 72 bytes)",
		},
	}

	for _, c := range cases {
		t.Run("rejects "+c.name, func(t *testing.T) {
			a := newAPI(t)

			a.request(http.MethodPost, "/api/users", "", userBody(c.fields)).
				hasError(t, http.StatusUnprocessableEntity, c.field, c.want)
		})
	}

	t.Run("rejects a body that is not the user envelope", func(t *testing.T) {
		a := newAPI(t)

		a.request(http.MethodPost, "/api/users", "", map[string]any{"username": "x"}).
			hasError(t, http.StatusUnprocessableEntity, "user", "can't be blank")
	})

	t.Run("answers 409 for a username or email that is taken", func(t *testing.T) {
		a := newAPI(t)
		a.register("dup")

		a.request(http.MethodPost, "/api/users", "", userBody(map[string]any{
			"username": "dup",
			"email":    "other@test.com",
			"password": "password123",
		})).hasError(t, http.StatusConflict, "username", "has already been taken")

		a.request(http.MethodPost, "/api/users", "", userBody(map[string]any{
			"username": "other",
			"email":    "DUP@test.com",
			"password": "password123",
		})).hasError(t, http.StatusConflict, "email", "has already been taken")
	})
}

func TestLogin(t *testing.T) {
	a := newAPI(t)
	a.register("lee")

	login := func(email, password string) result {
		return a.request(http.MethodPost, "/api/users/login", "", userBody(map[string]any{
			"email":    email,
			"password": password,
		}))
	}

	t.Run("returns the user with a token", func(t *testing.T) {
		res := login("lee@test.com", "password123").is(t, http.StatusOK)

		equal(t, "username", res.text("user", "username"), "lee")
		equal(t, "token is set", res.text("user", "token") != "", true)
	})

	t.Run("the token works", func(t *testing.T) {
		token := login("lee@test.com", "password123").text("user", "token")

		a.request(http.MethodGet, "/api/user", token, nil).is(t, http.StatusOK)
	})

	t.Run("answers 401 for a wrong password", func(t *testing.T) {
		login("lee@test.com", "wrongpassword").
			hasError(t, http.StatusUnauthorized, "credentials", "invalid")
	})

	t.Run("answers the same 401 for an unknown email", func(t *testing.T) {
		login("nobody@test.com", "password123").
			hasError(t, http.StatusUnauthorized, "credentials", "invalid")
	})

	t.Run("answers 422 for a blank or malformed field", func(t *testing.T) {
		login(
			"",
			"password123",
		).hasError(t, http.StatusUnprocessableEntity, "email", "can't be blank")

		login(
			"lee@",
			"password123",
		).hasError(t, http.StatusUnprocessableEntity, "email", "is invalid")

		login(
			"lee@test.com",
			"",
		).hasError(t, http.StatusUnprocessableEntity, "password", "can't be blank")
	})
}

func TestCurrentUser(t *testing.T) {
	a := newAPI(t)
	token := a.register("cy")

	t.Run("answers 401 without a token", func(t *testing.T) {
		a.request(http.MethodGet, "/api/user", "", nil).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("answers 401 for a token that is not valid", func(t *testing.T) {
		a.request(http.MethodGet, "/api/user", "not.a.token", nil).
			hasError(t, http.StatusUnauthorized, "token", "is invalid")
	})

	t.Run("answers 401 for a token whose signature was altered", func(t *testing.T) {
		forged := token[:len(token)-2] + "xx"

		a.request(http.MethodGet, "/api/user", forged, nil).
			hasError(t, http.StatusUnauthorized, "token", "is invalid")
	})

	t.Run("returns the user", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/user", token, nil).is(t, http.StatusOK)

		equal(t, "username", res.text("user", "username"), "cy")
	})

	t.Run("accepts the Bearer scheme too", func(t *testing.T) {
		a.request(http.MethodGet, "/api/user", "", nil, "Authorization", "Bearer "+token).
			is(t, http.StatusOK)
	})
}

func TestUpdateUser(t *testing.T) {
	a := newAPI(t)
	token := a.register("uma")
	a.register("taken")

	update := func(fields map[string]any) result {
		return a.request(http.MethodPut, "/api/user", token, userBody(fields))
	}

	t.Run("answers 401 without a token", func(t *testing.T) {
		a.request(http.MethodPut, "/api/user", "", userBody(map[string]any{"bio": "x"})).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("changes only the fields that are sent", func(t *testing.T) {
		res := update(map[string]any{"bio": "I write", "image": "https://img.test/uma.png"}).
			is(t, http.StatusOK)

		equal(t, "bio", res.text("user", "bio"), "I write")
		equal(t, "image", res.text("user", "image"), "https://img.test/uma.png")
		equal(t, "username stays", res.text("user", "username"), "uma")

		res = a.request(http.MethodGet, "/api/user", token, nil).is(t, http.StatusOK)

		equal(t, "bio is saved", res.text("user", "bio"), "I write")
	})

	t.Run("null clears a nullable field", func(t *testing.T) {
		res := update(map[string]any{"bio": nil}).is(t, http.StatusOK)

		equal(t, "bio", res.at("user", "bio"), nil)
		equal(t, "image stays", res.text("user", "image"), "https://img.test/uma.png")
	})

	t.Run("a new password replaces the old one", func(t *testing.T) {
		update(map[string]any{"password": "bonjour1"}).is(t, http.StatusOK)

		login := func(password string) int {
			return a.request(http.MethodPost, "/api/users/login", "", userBody(map[string]any{
				"email":    "uma@test.com",
				"password": password,
			})).status
		}

		equal(t, "old password", login("password123"), http.StatusUnauthorized)
		equal(t, "new password", login("bonjour1"), http.StatusOK)
	})

	t.Run("accepts a password of 64 characters", func(t *testing.T) {
		update(map[string]any{"password": strings.Repeat("a", 64)}).is(t, http.StatusOK)
	})

	rejected := []struct {
		name   string
		fields map[string]any
		field  string
		want   string
	}{
		{"blank email", map[string]any{"email": ""}, "email", "can't be blank"},
		{"null email", map[string]any{"email": nil}, "email", "can't be blank"},
		{"malformed email", map[string]any{"email": "not-an-email"}, "email", "is invalid"},
		{"blank username", map[string]any{"username": ""}, "username", "can't be blank"},
		{"null username", map[string]any{"username": nil}, "username", "can't be blank"},
		{"null password", map[string]any{"password": nil}, "password", "can't be blank"},
		{
			"short password",
			map[string]any{"password": "short7c"},
			"password",
			"is too short (minimum is 8 characters)",
		},
		{"no field at all", map[string]any{}, "user", "must include at least one field"},
	}

	for _, c := range rejected {
		t.Run("rejects "+c.name, func(t *testing.T) {
			update(c.fields).hasError(t, http.StatusUnprocessableEntity, c.field, c.want)
		})
	}

	t.Run("answers 409 for a username or email another user has", func(t *testing.T) {
		update(map[string]any{"username": "taken"}).
			hasError(t, http.StatusConflict, "username", "has already been taken")

		update(map[string]any{"email": "taken@test.com"}).
			hasError(t, http.StatusConflict, "email", "has already been taken")
	})

	t.Run("keeping your own username is not a conflict", func(t *testing.T) {
		update(map[string]any{"username": "uma"}).is(t, http.StatusOK)
	})
}
