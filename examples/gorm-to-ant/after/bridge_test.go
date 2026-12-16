package main

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	gormsqlite "github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/skudra-go/ant"
)

// gormUser is how a not yet moved part of the app still sees the users table.
type gormUser struct {
	ID        int64
	Name      string
	Age       int
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (gormUser) TableName() string { return "users" }

// During the move both libraries run on one *sql.DB: a row written by one is
// read by the other, with no second pool and no second set of connections.
func TestGORMAndAntShareOnePool(t *testing.T) {
	pool, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "test.db")))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pool.Close() })

	db, err := wrap(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}

	gdb, err := gorm.Open(&gormsqlite.Dialector{Conn: pool}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}

	legacy := gormUser{Name: "Ada", Age: 30}

	if err := gdb.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}

	user, err := db.Users.Find(t.Context(), legacy.ID)
	if err != nil {
		t.Fatal(err)
	}

	if user.Name != "Ada" {
		t.Errorf("ant read %q, want Ada", user.Name)
	}

	_, err = db.Users.
		Where(ant.Eq(&Users.ID, user.ID)).
		Update(t.Context(), ant.Set(&Users.Age, 0))
	if err != nil {
		t.Fatal(err)
	}

	var back gormUser

	if err := gdb.First(&back, legacy.ID).Error; err != nil {
		t.Fatal(err)
	}

	if back.Age != 0 {
		t.Errorf("GORM read age %d, want 0", back.Age)
	}
}
