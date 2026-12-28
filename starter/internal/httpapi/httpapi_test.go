package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/anttest"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"github.com/skudra-go/ant-examples/starter/internal/httpapi"
	"github.com/skudra-go/ant-examples/starter/internal/models"
	"github.com/skudra-go/ant-examples/starter/migrations"
)

// shared is opened once for every test, and holds the schema the migrations
// build, so a broken migration fails here before it reaches production.
var shared *models.AppDB

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		fmt.Println("TEST_DATABASE_URL is not set: the database tests skip")

		return m.Run()
	}

	ctx := context.Background()

	db, err := ant.Open[models.AppDB](ctx, postgres.Dialect, dsn)
	if err != nil {
		fmt.Println(err)

		return 1
	}

	defer db.Close()

	if err := migrate.Up(ctx, db, migrate.Config{FS: migrations.Files}); err != nil {
		fmt.Println(err)

		return 1
	}

	shared = db

	return m.Run()
}

// newAPI returns the API on a context in a transaction that rolls back when
// the test ends, so tests leave nothing behind and share one database.
func newAPI(t *testing.T) (http.Handler, *models.AppDB) {
	t.Helper()

	if shared == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	db := anttest.Isolate(t, shared)

	return httpapi.New(db), db
}

// call sends one request and decodes the JSON answer into a map.
func call(
	t *testing.T,
	api http.Handler,
	method, path, body string,
) (int, map[string]any) {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(),
		method,
		path,
		strings.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	api.ServeHTTP(recorder, request)

	var answer map[string]any

	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s %s: %v in %q", method, path, err, recorder.Body.String())
	}

	return recorder.Code, answer
}

func TestHealth(t *testing.T) {
	api, _ := newAPI(t)

	status, body := call(t, api, "GET", "/healthz", "")
	if status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("got %d %v", status, body)
	}
}

func TestCreateUser(t *testing.T) {
	api, db := newAPI(t)

	status, body := call(
		t,
		api,
		"POST",
		"/users",
		`{"name": " Ada ", "email": "Ada@Example.com"}`,
	)

	if status != http.StatusCreated {
		t.Fatalf("got %d %v", status, body)
	}

	if body["id"] == float64(0) || body["createdAt"] == nil {
		t.Fatalf("the server should fill the key and timestamps: %v", body)
	}

	stored, err := db.Users.Where(ant.Eq(&models.Users.Email, "ada@example.com")).
		Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if stored.Name != "Ada" {
		t.Fatalf("stored %q", stored.Name)
	}
}

func TestCreateUserRefusesTheKey(t *testing.T) {
	api, _ := newAPI(t)

	status, body := call(
		t,
		api,
		"POST",
		"/users",
		`{"id": 77, "name": "Ada", "email": "ada@example.com"}`,
	)

	if status != http.StatusBadRequest {
		t.Fatalf("a body naming the key should be refused, got %d %v", status, body)
	}
}

func TestCreateUserInvalid(t *testing.T) {
	api, _ := newAPI(t)

	status, body := call(
		t,
		api,
		"POST",
		"/users",
		`{"name": "", "email": "not an email"}`,
	)

	if status != http.StatusUnprocessableEntity {
		t.Fatalf("got %d %v", status, body)
	}

	fields, _ := body["fields"].(map[string]any)
	if fields["name"] == nil || fields["email"] == nil {
		t.Fatalf("want both fields named, got %v", body)
	}
}

func TestCreateUserTwice(t *testing.T) {
	api, _ := newAPI(t)

	user := `{"name": "Ada", "email": "ada@example.com"}`

	if status, body := call(t, api, "POST", "/users", user); status != http.StatusCreated {
		t.Fatalf("got %d %v", status, body)
	}

	if status, body := call(t, api, "POST", "/users", user); status != http.StatusConflict {
		t.Fatalf("a taken email should be a conflict, got %d %v", status, body)
	}
}

func TestReplaceUser(t *testing.T) {
	api, _ := newAPI(t)

	_, ada := call(t, api, "POST", "/users", `{"name": "Ada", "email": "ada@example.com"}`)
	path := fmt.Sprintf("/users/%v", ada["id"])

	call(t, api, "POST", path+"/posts", `{"title": "Hello, ant"}`)
	call(t, api, "POST", "/users", `{"name": "Bo", "email": "bo@example.com"}`)

	status, body := call(t, api, "PUT", path, `{"name": "Ada L", "email": "Ada.L@example.com"}`)
	if status != http.StatusOK || body["name"] != "Ada L" {
		t.Fatalf("got %d %v", status, body)
	}

	_, stored := call(t, api, "GET", path, "")
	if stored["name"] != "Ada L" || stored["email"] != "ada.l@example.com" {
		t.Fatalf("stored %v", stored)
	}

	if body["createdAt"] != stored["createdAt"] || stored["createdAt"] != ada["createdAt"] {
		t.Fatalf(
			"createdAt was %v, the answer has %v and the row %v",
			ada["createdAt"],
			body["createdAt"],
			stored["createdAt"],
		)
	}

	if posts, _ := stored["posts"].([]any); len(posts) != 1 {
		t.Fatalf("the user's posts should stay, got %v", stored)
	}

	for _, test := range []struct {
		name, path, body string
		status           int
	}{
		{"an email left out", path, `{"name": "Ada"}`, http.StatusUnprocessableEntity},
		{"an unknown user", "/users/999999", `{"name": "Cy", "email": "cy@example.com"}`, http.StatusNotFound},
		{"a taken email", path, `{"name": "Ada", "email": "bo@example.com"}`, http.StatusConflict},
	} {
		if status, body := call(t, api, "PUT", test.path, test.body); status != test.status {
			t.Errorf("%s: want %d, got %d %v", test.name, test.status, status, body)
		}
	}
}

func TestGetUserNotFound(t *testing.T) {
	api, _ := newAPI(t)

	if status, body := call(t, api, "GET", "/users/999999", ""); status != http.StatusNotFound {
		t.Fatalf("got %d %v", status, body)
	}

	if status, body := call(t, api, "GET", "/users/abc", ""); status != http.StatusBadRequest {
		t.Fatalf("got %d %v", status, body)
	}
}

func TestPosts(t *testing.T) {
	api, _ := newAPI(t)

	_, user := call(t, api, "POST", "/users", `{"name": "Ada", "email": "ada@example.com"}`)
	userPath := fmt.Sprintf("/users/%v", user["id"])

	status, post := call(t, api, "POST", userPath+"/posts", `{"title": "Hello, ant"}`)
	if status != http.StatusCreated || post["published"] != false {
		t.Fatalf("got %d %v", status, post)
	}

	postPath := fmt.Sprintf("/posts/%v", post["id"])

	status, post = call(t, api, "PATCH", postPath, `{"published": true}`)
	if status != http.StatusOK || post["published"] != true || post["title"] != "Hello, ant" {
		t.Fatalf("got %d %v", status, post)
	}

	status, body := call(t, api, "PATCH", postPath, `{"title": ""}`)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("an empty title should be refused, got %d %v", status, body)
	}

	_, user = call(t, api, "GET", userPath, "")

	posts, _ := user["posts"].([]any)
	if len(posts) != 1 || posts[0].(map[string]any)["published"] != true {
		t.Fatalf("want the saved post with the user, got %v", user)
	}
}

func TestCreatePostForMissingUser(t *testing.T) {
	api, _ := newAPI(t)

	status, body := call(t, api, "POST", "/users/999999/posts", `{"title": "Nobody's post"}`)
	if status != http.StatusNotFound {
		t.Fatalf("got %d %v", status, body)
	}
}

func TestListUsers(t *testing.T) {
	api, _ := newAPI(t)

	for _, name := range []string{"Cy", "Ada", "Bo"} {
		call(
			t,
			api,
			"POST",
			"/users",
			fmt.Sprintf(`{"name": %q, "email": "%s@example.com"}`, name, strings.ToLower(name)),
		)
	}

	status, page := call(t, api, "GET", "/users?size=2&sort=name", "")
	if status != http.StatusOK || page["total"] != float64(3) {
		t.Fatalf("got %d %v", status, page)
	}

	items, _ := page["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["name"] != "Ada" {
		t.Fatalf("want Ada and Bo, got %v", items)
	}

	for _, query := range []string{"page=0", "size=x", "sort=password"} {
		if status, body := call(
			t,
			api,
			"GET",
			"/users?"+query,
			"",
		); status != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d %v", query, status, body)
		}
	}
}
