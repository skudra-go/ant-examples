package models

import (
	"context"
	"strings"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/validate"
)

type User struct {
	Base

	Name  string `json:"name"`
	Email string `json:"email" ant:"unique"`
}

var Users = ant.Fields[User]()

func (u *User) Configure(b *ant.ModelBuilder[User]) {
	b.Validate(&Users.Name, validate.Required[string]())
	b.Validate(&Users.Email, validate.Email)
}

// BeforeInsert stores the email in lower case, because PostgreSQL's unique index
// compares text by case: Ann@example.com and ann@example.com would both be
// accepted. It hides Base's BeforeInsert, so it calls it first, or the user
// would be refused with ant.ErrZeroKey.
//
// Field rules run before this hook, so validate.Email sees the email as given,
// spaces and all: services.CreateUser normalizes it before the write. The hook
// covers the other writes of a User, such as a session's SaveChanges.
func (u *User) BeforeInsert(ctx context.Context) error {
	if err := u.Base.BeforeInsert(ctx); err != nil {
		return err
	}

	u.Email = NormalizeEmail(u.Email)

	return nil
}

// BeforeUpdate keeps a changed email in lower case too.
func (u *User) BeforeUpdate(context.Context) error {
	u.Email = NormalizeEmail(u.Email)

	return nil
}

// NormalizeEmail is the form an email is stored and looked up in.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
