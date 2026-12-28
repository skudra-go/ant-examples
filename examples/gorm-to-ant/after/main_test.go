package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func newTestDB(t *testing.T) *AppDB {
	t.Helper()

	pool, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "test.db")))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pool.Close() })

	db, err := wrap(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}

	return db
}

func seedUser(t *testing.T, db *AppDB, name string, age int, posts int) *User {
	t.Helper()

	user := &User{Name: name, Age: age}

	if err := db.Users.Insert(t.Context(), user); err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= posts; i++ {
		post := &Post{UserID: user.ID, Title: fmt.Sprintf("%s post %d", name, i)}

		if err := db.Posts.Insert(t.Context(), post); err != nil {
			t.Fatal(err)
		}
	}

	return user
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	return rec
}

func titles(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var posts []postJSON

	if err := json.Unmarshal(rec.Body.Bytes(), &posts); err != nil {
		t.Fatal(err)
	}

	out := make([]string, 0, len(posts))

	for _, p := range posts {
		out = append(out, p.Title)
	}

	return out
}

func TestListPostsNewestFirstAndPaged(t *testing.T) {
	db := newTestDB(t)
	h := newHandler(db)
	ada := seedUser(t, db, "Ada", 30, 5)

	seedUser(t, db, "Bob", 40, 2)

	path := fmt.Sprintf("/users/%d/posts", ada.ID)

	cases := []struct {
		query string
		want  string
	}{
		{"", "Ada post 5,Ada post 4,Ada post 3,Ada post 2,Ada post 1"},
		{"?limit=2", "Ada post 5,Ada post 4"},
		{"?limit=2&offset=2", "Ada post 3,Ada post 2"},
		{"?limit=2&offset=4", "Ada post 1"},
		{"?offset=9", ""},
	}

	for _, c := range cases {
		got := strings.Join(titles(t, do(h, "GET", path+c.query, "")), ",")
		if got != c.want {
			t.Errorf("%q: got %q, want %q", c.query, got, c.want)
		}
	}
}

func TestListPostsRejectsBadPaging(t *testing.T) {
	db := newTestDB(t)
	h := newHandler(db)
	ada := seedUser(t, db, "Ada", 30, 1)

	for _, query := range []string{"?limit=0", "?limit=x", "?limit=101", "?offset=-1"} {
		rec := do(h, "GET", fmt.Sprintf("/users/%d/posts%s", ada.ID, query), "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", query, rec.Code)
		}
	}
}

func TestUnknownUserIs404(t *testing.T) {
	h := newHandler(newTestDB(t))

	if rec := do(h, "GET", "/users/99/posts", ""); rec.Code != http.StatusNotFound {
		t.Errorf("list: status %d, want 404", rec.Code)
	}

	if rec := do(h, "PATCH", "/users/99", `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("patch: status %d, want 404", rec.Code)
	}
}

// The same requests as before/'s test. Update writes the row, zeros included, keeps
// CreatedAt, and refuses an ID that no row has.
func TestPutReplacesTheUser(t *testing.T) {
	db := newTestDB(t)
	h := newHandler(db)
	ada := seedUser(t, db, "Ada", 30, 0)

	rec := do(h, "PUT", fmt.Sprintf("/users/%d", ada.ID), `{"name":"Grace"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	stored, err := db.Users.Find(t.Context(), ada.ID)
	if err != nil {
		t.Fatal(err)
	}

	if stored.Name != "Grace" || stored.Age != 0 || !stored.CreatedAt.Equal(ada.CreatedAt) {
		t.Errorf("stored %+v; want Grace, 0, created %v", stored, ada.CreatedAt)
	}

	if rec := do(h, "PUT", "/users/99", `{"name":"Nobody"}`); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown ID: status %d, want 404", rec.Code)
	}

	if n, err := db.Users.Count(t.Context()); err != nil || n != 1 {
		t.Errorf("%d users, %v; want 1", n, err)
	}
}

func TestPatchChangesName(t *testing.T) {
	db := newTestDB(t)
	h := newHandler(db)
	ada := seedUser(t, db, "Ada", 30, 0)

	rec := do(h, "PATCH", fmt.Sprintf("/users/%d", ada.ID), `{"name":"Grace"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	stored, err := db.Users.Find(t.Context(), ada.ID)
	if err != nil {
		t.Fatal(err)
	}

	if stored.Name != "Grace" || stored.Age != 30 {
		t.Errorf("stored %q, %d; want Grace, 30", stored.Name, stored.Age)
	}
}

// The same request as before/'s test: a tracked field that became 0 is written.
func TestPatchAgeZeroIsWrittenByAnt(t *testing.T) {
	db := newTestDB(t)
	h := newHandler(db)
	ada := seedUser(t, db, "Ada", 30, 0)

	rec := do(h, "PATCH", fmt.Sprintf("/users/%d", ada.ID), `{"age":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	stored, err := db.Users.Find(t.Context(), ada.ID)
	if err != nil {
		t.Fatal(err)
	}

	if stored.Age != 0 || stored.Name != "Ada" {
		t.Errorf("stored %q, %d; want Ada, 0", stored.Name, stored.Age)
	}
}
