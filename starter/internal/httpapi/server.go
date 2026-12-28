// Package httpapi is the JSON API: the routes, a session per request, and the
// one place that turns errors into statuses.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/skudra-go/ant-examples/starter/internal/models"
)

// maxBody caps a request body, so a client cannot make a handler read without
// end.
const maxBody = 1 << 20

// New returns the API's handler. db is the context from ant.Open, opened once
// in main and shared by every request. In a test it is the context
// anttest.Isolate returns, so the requests run in the test's transaction.
func New(db *models.AppDB) http.Handler {
	mux := http.NewServeMux()

	// The health check pings the pool. It needs no session.
	mux.HandleFunc("GET /healthz", health(db))

	// Everything else gets a session per request.
	api := http.NewServeMux()
	api.HandleFunc("GET /users", listUsers)
	api.HandleFunc("POST /users", createUser)
	api.HandleFunc("GET /users/{id}", getUser)
	api.HandleFunc("PUT /users/{id}", replaceUser)
	api.HandleFunc("POST /users/{id}/posts", createPost)
	api.HandleFunc("PATCH /posts/{id}", updatePost)

	mux.Handle("/", WithSession(db)(api))

	return mux
}

// health answers 200 while the database answers within two seconds, and 503
// when it does not, so a load balancer stops sending requests to an instance
// that cannot serve them.
func health(db *models.AppDB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.DB().PingContext(ctx); err != nil {
			writeMessage(w, http.StatusServiceUnavailable, "database unavailable")

			return
		}

		writeJSON(
			w,
			http.StatusOK,
			map[string]string{"status": "ok"},
		)
	}
}

// decode reads a JSON body into in, an input struct of the fields a client may
// set. Decoding into a model would let the body choose its key, its timestamps
// and its relations.
func decode(w http.ResponseWriter, r *http.Request, in any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(in); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return err
		}

		return fmt.Errorf("%w: %v", errBadRequest, err)
	}

	return nil
}

// pathID reads an int64 path parameter.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s is not a number", errBadRequest, name)
	}

	return id, nil
}

// queryInt reads an integer query parameter, or fallback when it is absent.
func queryInt(r *http.Request, name string, fallback int) (int, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return fallback, nil
	}

	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("%w: %s is not a number", errBadRequest, name)
	}

	return n, nil
}
