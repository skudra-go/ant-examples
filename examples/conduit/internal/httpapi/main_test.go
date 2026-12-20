package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	// Registers the "pgx" driver the reachability check opens.
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant/anttest"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/database"
	"github.com/skudra-go/ant-examples/examples/conduit/internal/httpapi"
	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

// shared is the one connection pool of the test run, opened in TestMain. Each
// test works in a transaction of its own on it (see newAPI).
var (
	shared     *models.DB
	skipReason string
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

	dsn := os.Getenv("CONDUIT_TEST_DSN")
	if dsn == "" {
		dsn = database.DefaultDSN
	}

	err := ping(ctx, dsn)
	if err != nil {
		// The tests skip, and say why. An unreachable database is not a
		// failure of the code under test.
		skipReason = err.Error()

		return m.Run()
	}

	db, err := database.Open(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)

		return 1
	}

	defer db.Close()

	// The migrations are part of what the tests check: the schema comes from
	// the SQL files, as in production, and not from EnsureCreated.
	err = database.Migrate(ctx, db)
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)

		return 1
	}

	shared = db

	return m.Run()
}

func ping(ctx context.Context, dsn string) error {
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}

	defer pool.Close()

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	return pool.PingContext(ctx)
}

// api is the handler under test and the database it runs on.
type api struct {
	t       *testing.T
	db      *models.DB
	handler http.Handler
}

// newAPI builds the API on a transaction that rolls back when the test ends,
// so tests share a database and see nothing of each other. Each request
// takes its session from that transaction, and SaveChanges inside it uses a
// savepoint.
func newAPI(t *testing.T) *api {
	t.Helper()

	if shared == nil {
		t.Skipf(
			"PostgreSQL is not reachable (%s): run make up, or set CONDUIT_TEST_DSN",
			skipReason,
		)
	}

	db := anttest.Isolate(t, shared)

	handler := httpapi.New(httpapi.Config{
		DB:     db,
		Secret: []byte("test-secret"),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	return &api{t: t, db: db, handler: handler}
}

// result is a response with its JSON body decoded.
type result struct {
	status int
	header http.Header
	body   map[string]any
}

// request sends one request. token is sent as the spec says, and extra holds
// header name and value pairs.
func (a *api) request(method, path, token string, body any, extra ...string) result {
	a.t.Helper()

	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			a.t.Fatal(err)
		}

		reader = bytes.NewReader(data)
	}

	req := httptest.NewRequestWithContext(a.t.Context(), method, path, reader)

	if token != "" {
		req.Header.Set("Authorization", "Token "+token)
	}

	for i := 0; i+1 < len(extra); i += 2 {
		req.Header.Set(extra[i], extra[i+1])
	}

	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)

	res := result{status: rec.Code, header: rec.Header()}

	if rec.Body.Len() > 0 {
		err := json.Unmarshal(rec.Body.Bytes(), &res.body)
		if err != nil {
			a.t.Fatalf("%s %s: response is not a JSON object: %v\n%s", method, path, err, rec.Body)
		}
	}

	return res
}

// at follows keys (strings) and indexes (ints) into the body. It returns nil
// for a path that is not there.
func (r result) at(path ...any) any {
	var node any = r.body

	for _, step := range path {
		switch step := step.(type) {
		case string:
			object, ok := node.(map[string]any)
			if !ok {
				return nil
			}

			node = object[step]
		case int:
			list, ok := node.([]any)
			if !ok || step >= len(list) {
				return nil
			}

			node = list[step]
		}
	}

	return node
}

// size is the number of keys of an object, or of items of a list, at path.
func (r result) size(path ...any) int {
	switch node := r.at(path...).(type) {
	case map[string]any:
		return len(node)
	case []any:
		return len(node)
	}

	return -1
}

func (r result) text(path ...any) string {
	text, _ := r.at(path...).(string)

	return text
}

func (r result) number(path ...any) float64 {
	number, _ := r.at(path...).(float64)

	return number
}

// is fails the test unless the response has this status.
func (r result) is(t *testing.T, status int) result {
	t.Helper()

	if r.status != status {
		t.Fatalf("status = %d, want %d; body %v", r.status, status, r.body)
	}

	return r
}

// hasError fails unless the response is {"errors": {field: [message]}} and
// that is the only key in errors, as the spec's tests check.
func (r result) hasError(t *testing.T, status int, field, message string) {
	t.Helper()

	r.is(t, status)

	if got := r.text("errors", field, 0); got != message {
		t.Fatalf("errors.%s[0] = %q, want %q; body %v", field, got, message, r.body)
	}

	if n := r.size("errors"); n != 1 {
		t.Fatalf("errors has %d keys, want 1: %v", n, r.body)
	}
}

// equal fails the test with a message when got differs from expected.
func equal[T comparable](t *testing.T, what string, got, expected T) {
	t.Helper()

	if got != expected {
		t.Fatalf("%s = %v, want %v", what, got, expected)
	}
}

// register signs a user up and returns the token. The email is the username
// at test.com and the password is "password123".
func (a *api) register(username string) string {
	a.t.Helper()

	res := a.request(http.MethodPost, "/api/users", "", map[string]any{
		"user": map[string]any{
			"username": username,
			"email":    username + "@test.com",
			"password": "password123",
		},
	}).is(a.t, http.StatusCreated)

	return res.text("user", "token")
}

// publish creates an article and returns its slug.
func (a *api) publish(token, title string, tags ...string) string {
	a.t.Helper()

	if tags == nil {
		tags = []string{}
	}

	res := a.request(http.MethodPost, "/api/articles", token, map[string]any{
		"article": map[string]any{
			"title":       title,
			"description": "About " + title,
			"body":        "Body of " + title,
			"tagList":     tags,
		},
	}).is(a.t, http.StatusCreated)

	return res.text("article", "slug")
}

// slugOf is what the API makes of a title.
func slugOf(title string) string {
	return strings.ReplaceAll(strings.ToLower(title), " ", "-")
}
