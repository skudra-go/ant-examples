// Package models holds the application's tables: one struct per table, the DB
// type that lists them, and a probe per model for naming columns in queries.
//
// After changing a struct here, run make diff name=<what_changed> to write the
// migration, and make migrate to apply it.
package models

import (
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/validate"
)

// AppDB is the database. ant.Open fills in its tables, and cmd/migrate reads the
// models from it.
type AppDB struct {
	ant.Context
	Users ant.Table[User]
	Posts ant.Table[Post]
}

// User has many posts, through Post.UserID.
//
// ant.Base is the key and the timestamps: ID int64, which the database
// generates, and CreatedAt and UpdatedAt, which ant stamps. Its JSON keys are
// id, createdAt and updatedAt. Replace it with a struct of your own to change
// the key's type.
type User struct {
	ant.Base
	Name  string `json:"name"`
	Email string `json:"email"  ant:"unique"`
	// Posts is loaded only when a query asks for it with Include.
	Posts []Post `json:"posts,omitempty"`
}

// Configure checks a user before every insert and update. A failure is an
// *ant.ValidationError per field, which the API answers with a 422.
func (User) Configure(b *ant.ModelBuilder[User]) {
	b.Validate(
		&Users.Name,
		validate.All(
			validate.Required[string](),
			validate.MaxLength(100),
		),
	)

	b.Validate(
		&Users.Email,
		validate.Email,
	)
}

// Post belongs to a user.
type Post struct {
	ant.Base
	UserID    int64  `json:"userId"`
	Title     string `json:"title"`
	Published bool   `json:"published"`
	User      *User  `json:"user,omitempty"`
}

// Configure checks a post, and deletes a user's posts with the user.
func (Post) Configure(b *ant.ModelBuilder[Post]) {
	b.Validate(
		&Posts.Title,
		validate.All(
			validate.Required[string](),
			validate.MaxLength(200),
		),
	)

	b.Index(&Posts.UserID)
	b.BelongsTo(&Posts.User).OnDelete(ant.Cascade)
}

// Probes name columns: &Users.Email is the users.email column. They never hold
// data.
var (
	Users = ant.Fields[User]()
	Posts = ant.Fields[Post]()
)
