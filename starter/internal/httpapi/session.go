package httpapi

import (
	"context"
	"net/http"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/starter/internal/models"
)

type sessionKey struct{}

// WithSession gives each request a session of its own: a context on db's pool
// that tracks what it loads, so a handler changes a struct and calls
// SaveChanges. A session serves one request at a time, so it is never shared
// between requests, and it needs no closing. The db from ant.Open is the one
// to share.
//
// It is a func(http.Handler) http.Handler, the shape chi's Use and
// echo.WrapMiddleware take as well.
func WithSession(db *models.AppDB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(
				r.Context(),
				sessionKey{},
				ant.Session(db),
			)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Session returns the request's session, which WithSession put in its
// context.
func Session(ctx context.Context) *models.AppDB {
	session, ok := ctx.Value(sessionKey{}).(*models.AppDB)
	if !ok {
		panic("httpapi: the request did not pass through WithSession")
	}

	return session
}
