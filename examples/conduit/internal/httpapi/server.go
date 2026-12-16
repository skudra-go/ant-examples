// Package httpapi is the RealWorld "Conduit" API on net/http: the router, the
// middleware, and one file of handlers per part of the spec. Handlers call ant
// directly. They are short enough that a repository layer would only rename
// what ant already says.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

// Config is what the API needs from the outside.
type Config struct {
	// DB is the context from ant.Open. It does not track changes, so every
	// request takes a session of its own from it (see withSession).
	DB *models.DB
	// Secret signs the tokens.
	Secret []byte
	Logger *slog.Logger
}

// Server holds what handlers share. Nothing in it changes after New.
type Server struct {
	db       *models.DB
	secret   []byte
	logger   *slog.Logger
	tokenTTL time.Duration
}

// handlerFunc is a handler that returns its error. handle turns a returned
// error into a response in one place (Server.fail), so a handler never writes
// an error status by hand.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (s *Server) handle(h handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err != nil {
			s.fail(w, r, err)
		}
	}
}

// New returns the API as an http.Handler.
func New(cfg Config) http.Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	s := &Server{
		db:       cfg.DB,
		secret:   cfg.Secret,
		logger:   cfg.Logger,
		tokenTTL: 72 * time.Hour,
	}

	mux := http.NewServeMux()
	s.routes(mux)

	// The outermost middleware runs first: log the request, recover from a
	// panic with the request's logger at hand, then open the session.
	return requestLog(s.logger)(recoverer(s.withSession(mux)))
}

// routes registers the spec's endpoints. Patterns with a method and a
// {wildcard} are Go 1.22's: "GET /api/articles/feed" wins over
// "GET /api/articles/{slug}" because it is more specific.
func (s *Server) routes(mux *http.ServeMux) {
	handle := func(pattern string, h handlerFunc) {
		mux.HandleFunc(pattern, s.handle(h))
	}

	// required answers 401 without a valid token. optional lets an anonymous
	// caller through, and still answers 401 to a token that is invalid.
	required := func(h handlerFunc) handlerFunc { return s.authenticate(h, true) }
	optional := func(h handlerFunc) handlerFunc { return s.authenticate(h, false) }

	handle("POST /api/users/login", s.login)
	handle("POST /api/users", s.register)
	handle("GET /api/user", required(s.currentUser))
	handle("PUT /api/user", required(s.updateUser))

	handle("GET /api/profiles/{username}", optional(s.getProfile))
	handle("POST /api/profiles/{username}/follow", required(s.follow))
	handle("DELETE /api/profiles/{username}/follow", required(s.unfollow))

	handle("GET /api/articles/feed", required(s.feed))
	handle("GET /api/articles", optional(s.listArticles))
	handle("POST /api/articles", required(s.createArticle))
	handle("GET /api/articles/{slug}", optional(s.getArticle))
	handle("PUT /api/articles/{slug}", required(s.updateArticle))
	handle("DELETE /api/articles/{slug}", required(s.deleteArticle))

	handle("POST /api/articles/{slug}/favorite", required(s.favorite))
	handle("DELETE /api/articles/{slug}/favorite", required(s.unfavorite))

	handle("GET /api/articles/{slug}/comments", optional(s.listComments))
	handle("POST /api/articles/{slug}/comments", required(s.createComment))
	handle("DELETE /api/articles/{slug}/comments/{id}", required(s.deleteComment))

	handle("GET /api/tags", s.listTags)

	handle("/", func(http.ResponseWriter, *http.Request) error {
		return notFound("route")
	})
}
