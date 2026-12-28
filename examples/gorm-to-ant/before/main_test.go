package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTestServer(t *testing.T) (http.Handler, *gorm.DB) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}

	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}

	// Closed before the folder goes, which Windows asks for.
	t.Cleanup(func() { _ = pool.Close() })

	if err := db.AutoMigrate(&User{}, &Post{}); err != nil {
		t.Fatal(err)
	}

	return newHandler(db), db
}

func seedUser(t *testing.T, db *gorm.DB, name string, age int, posts int) User {
	t.Helper()

	user := User{Name: name, Age: age}

	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= posts; i++ {
		post := Post{UserID: user.ID, Title: fmt.Sprintf("%s post %d", name, i)}

		if err := db.Create(&post).Error; err != nil {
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
	h, db := newTestServer(t)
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
	h, db := newTestServer(t)
	ada := seedUser(t, db, "Ada", 30, 1)

	for _, query := range []string{"?limit=0", "?limit=x", "?limit=101", "?offset=-1"} {
		rec := do(h, "GET", fmt.Sprintf("/users/%d/posts%s", ada.ID, query), "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", query, rec.Code)
		}
	}
}

func TestUnknownUserIs404(t *testing.T) {
	h, _ := newTestServer(t)

	if rec := do(h, "GET", "/users/99/posts", ""); rec.Code != http.StatusNotFound {
		t.Errorf("list: status %d, want 404", rec.Code)
	}

	if rec := do(h, "PATCH", "/users/99", `{"name":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("patch: status %d, want 404", rec.Code)
	}
}

// This test pins what Save does with an entity built from a request: it clears
// CreatedAt, and an ID that no row has becomes a new user.
func TestPutReplacesTheUser(t *testing.T) {
	h, db := newTestServer(t)
	ada := seedUser(t, db, "Ada", 30, 0)

	rec := do(h, "PUT", fmt.Sprintf("/users/%d", ada.ID), `{"name":"Grace"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var stored User

	if err := db.First(&stored, ada.ID).Error; err != nil {
		t.Fatal(err)
	}

	if stored.Name != "Grace" || stored.Age != 0 {
		t.Errorf("stored %q, %d; want Grace, 0", stored.Name, stored.Age)
	}

	if !stored.CreatedAt.IsZero() {
		t.Errorf("CreatedAt is %v: GORM was expected to clear it", stored.CreatedAt)
	}

	if rec := do(h, "PUT", "/users/99", `{"name":"Nobody"}`); rec.Code != http.StatusOK {
		t.Errorf("an unknown ID: status %d, GORM was expected to insert it", rec.Code)
	}

	var n int64

	if err := db.Model(&User{}).Count(&n).Error; err != nil || n != 2 {
		t.Errorf("%d users, %v; want 2", n, err)
	}
}

func TestPatchChangesName(t *testing.T) {
	h, db := newTestServer(t)
	ada := seedUser(t, db, "Ada", 30, 0)

	rec := do(h, "PATCH", fmt.Sprintf("/users/%d", ada.ID), `{"name":"Grace"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var stored User

	if err := db.First(&stored, ada.ID).Error; err != nil {
		t.Fatal(err)
	}

	if stored.Name != "Grace" || stored.Age != 30 {
		t.Errorf("stored %q, %d; want Grace, 30", stored.Name, stored.Age)
	}
}

// This test pins the GORM behaviour the move surfaced: a struct passed to Updates
// skips zero fields, so "age": 0 answers 200 and changes nothing.
func TestPatchAgeZeroIsSkippedByGORM(t *testing.T) {
	h, db := newTestServer(t)
	ada := seedUser(t, db, "Ada", 30, 0)

	rec := do(h, "PATCH", fmt.Sprintf("/users/%d", ada.ID), `{"age":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var stored User

	if err := db.First(&stored, ada.ID).Error; err != nil {
		t.Fatal(err)
	}

	if stored.Age != 30 {
		t.Errorf("age is %d: GORM was expected to skip the zero and keep 30", stored.Age)
	}
}

// GORM's documented way around it: a map, or Select, writes zeros.
func TestUpdatesWithMapWritesZero(t *testing.T) {
	_, db := newTestServer(t)
	ada := seedUser(t, db, "Ada", 30, 0)

	if err := db.Model(&ada).Updates(map[string]any{"age": 0}).Error; err != nil {
		t.Fatal(err)
	}

	var stored User

	if err := db.First(&stored, ada.ID).Error; err != nil {
		t.Fatal(err)
	}

	if stored.Age != 0 {
		t.Errorf("age is %d, want 0", stored.Age)
	}
}
