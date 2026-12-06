package feature_test

import (
	"errors"
	"net/http"
	"testing"

	"go.laravel.com/web"

	"app/antlaravel"
	"app/models"
	"app/tests"
)

// TestRefusedWritesAreAConflict sends the database two writes it refuses, and
// checks that antlaravel answers each with a 409, as Laravel's own models do.
func TestRefusedWritesAreAConflict(t *testing.T) {
	client, fixture := tests.NewSeeded(t)
	posts := antlaravel.DB[models.AppDB](client.Context()).Posts
	taken := fixture.Posts[0]

	for name, post := range map[string]*models.Post{
		"unique violation": {
			ID:     taken.ID,
			UserID: taken.UserID,
			Title:  "same key",
			Body:   "-",
		},
		"foreign key violation": {
			UserID: -1,
			Title:  "no author",
			Body:   "-",
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := posts.Insert(client.Context(), post)
			if err == nil {
				t.Fatal("want the database to refuse the insert")
			}

			got := antlaravel.HTTPError(err)

			if status := web.StatusOf(got); status != http.StatusConflict {
				t.Errorf("status %d, want %d: %v", status, http.StatusConflict, err)
			}

			if !errors.Is(got, err) {
				t.Error("the error no longer wraps ant's")
			}
		})
	}
}
