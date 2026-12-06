// Package postinput holds the request input that both sides of the
// comparison take. Validation is Laravel's on both sides: ant only replaces
// the model layer.
package postinput

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
)

// PerPage is the size of a page of posts.
const PerPage = 15

// Filters is the list's query string, such as ?min_votes=10&page=2.
type Filters struct {
	MinVotes int64 `json:"min_votes"`
}

// Store is the body that creates a post.
type Store struct {
	UserID int64  `json:"user_id"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

func (f *Store) Rules() validation.Rules {
	return validation.For(
		f,
		rule.Field(&f.UserID, rule.Required, model.Exists[models.User]()),
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required),
	)
}

// Rename is the body that changes a post's title and nothing else.
type Rename struct {
	Title string `json:"title"`
}

func (f *Rename) Rules() validation.Rules {
	return validation.For(
		f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
	)
}
