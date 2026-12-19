package models

import "github.com/skudra-go/ant"

// User is an account. ant.Base adds ID, CreatedAt and UpdatedAt, which ant
// fills in and keeps current.
type User struct {
	ant.Base

	Username     string `ant:"unique"`
	Email        string `ant:"unique"`
	PasswordHash string
	Bio          *string // nullable: a pointer can hold NULL
	Image        *string

	// Following is the many-to-many relation through the follows table: the
	// users this one follows. ant.Link and ant.Unlink change it without loading
	// anything.
	Following []User
}

// Configure holds what the struct alone cannot say.
func (User) Configure(b *ant.ModelBuilder[User]) {
	// A sensitive column never shows up in ant's logs, even with values on.
	b.Column(&Users.PasswordHash).Sensitive()

	// Both ends of the join table are users, so the column names cannot come
	// from the model names: say which one is the follower.
	b.ManyToMany(&Users.Following).
		Through("follows").
		PivotColumns("follower_id", "followed_id")
}
