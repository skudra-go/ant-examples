package httpapi

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/logging"
	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

type sessionKey struct{}

// withSession gives each request an ant session of its own. A session tracks
// what it loads, so a handler can change a struct and call SaveChanges, and it
// serves one operation at a time: sharing one between requests fails with
// ant.ErrConcurrentUse. The session needs no closing, and the pool behind it
// is the one ant.Open made.
func (s *Server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := ant.Session(s.db)
		ctx := context.WithValue(r.Context(), sessionKey{}, session)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// dbOf returns the request's session.
func dbOf(r *http.Request) *models.DB {
	return r.Context().Value(sessionKey{}).(*models.DB)
}

// requestLog logs one line per request, and puts a logger that carries the
// request ID in the context. ant's statement interceptor logs through it.
func requestLog(base *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			id := rand.Text()
			logger := base.With("request_id", id)
			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

			w.Header().Set("X-Request-Id", id)
			next.ServeHTTP(recorder, r.WithContext(logging.With(r.Context(), logger)))

			logger.Info(
				"request",
				"method",
				r.Method,
				"path",
				r.URL.Path,
				"status",
				recorder.status,
				"duration",
				time.Since(start),
			)
		})
	}
}

// statusRecorder remembers the status a handler wrote.
type statusRecorder struct {
	http.ResponseWriter

	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

// recoverer turns a panic in a handler into a 500 and a log line. net/http
// would only close the connection.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logging.From(r.Context()).Error(
					"panic",
					"panic",
					recovered,
					"stack",
					string(debug.Stack()),
				)

				writeJSON(w, r, http.StatusInternalServerError, errorBody(map[string][]string{
					"server": {"internal error"},
				}))
			}
		}()

		next.ServeHTTP(w, r)
	})
}
