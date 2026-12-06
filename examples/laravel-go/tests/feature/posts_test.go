package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

// sides are the two route prefixes: Laravel's model package and ant. Every
// test here runs against both, with the same rows, which ant committed (see
// tests.NewSeeded).
var sides = []string{"model", "ant"}

func eachSide(t *testing.T, test func(t *testing.T, base string)) {
	for _, side := range sides {
		t.Run(side, func(t *testing.T) {
			test(t, "/api/"+side+"/posts")
		})
	}
}

func TestIndexFiltersOrdersAndLoadsRelations(t *testing.T) {
	eachSide(t, func(t *testing.T, base string) {
		client, fixture := tests.NewSeeded(t)
		hello, typed := fixture.Posts[0], fixture.Posts[1]

		client.GetJSON(base+"?min_votes=10").
			AssertOK().
			AssertJSONPath("total", 2).
			AssertJSONPath("per_page", 15).
			AssertJSONPath("data.0.id", typed.ID).
			AssertJSONPath("data.0.user.name", "Ada").
			AssertJSONPath("data.1.id", hello.ID).
			AssertJSONPath("data.1.user.name", "Taylor").
			AssertJSONPath("data.1.comments.0.body", "Nice").
			AssertJSONPath("data.1.comments.1.body", "Thanks").
			AssertJSONCount("data.1.comments", 2)

		client.GetJSON(base+"?min_votes=10&page=2").
			AssertOK().
			AssertJSONCount("data", 0)
	})
}

func TestShowFindsThePostFromTheRoute(t *testing.T) {
	eachSide(t, func(t *testing.T, base string) {
		client, fixture := tests.NewSeeded(t)
		hello := fixture.Posts[0]

		client.GetJSON(fmt.Sprintf("%s/%d", base, hello.ID)).
			AssertOK().
			AssertJSONPath("title", "Hello").
			AssertJSONPath("user.name", "Taylor").
			AssertJSONCount("comments", 2)

		client.GetJSON(fmt.Sprintf("%s/%d", base, hello.ID+1_000_000)).AssertNotFound()
		client.GetJSON(base + "/hello").AssertNotFound()
	})
}

func TestStoreCreatesAPost(t *testing.T) {
	eachSide(t, func(t *testing.T, base string) {
		client, fixture := tests.NewSeeded(t)
		author := fixture.Users[1]

		client.PostJSON(base, map[string]any{
			"user_id": author.ID,
			"title":   "Fresh",
			"body":    "Just written",
		}).
			AssertCreated().
			AssertJSONPath("title", "Fresh").
			AssertJSONPath("votes", 0).
			AssertJSONPathWhere("id", func(id int64) bool { return id > 0 })

		client.AssertDatabaseHas("posts", db.Values{
			"user_id": author.ID,
			"title":   "Fresh",
		})
	})
}

func TestStoreRefusesInvalidInput(t *testing.T) {
	eachSide(t, func(t *testing.T, base string) {
		client, fixture := tests.NewSeeded(t)

		client.PostJSON(base, map[string]any{
			"user_id": fixture.Users[0].ID,
			"body":    "No title",
		}).
			AssertUnprocessable().
			AssertInvalid("title")

		client.PostJSON(base, map[string]any{
			"user_id": fixture.Users[1].ID + 1_000_000,
			"title":   "Nobody wrote this",
			"body":    "-",
		}).
			AssertUnprocessable().
			AssertInvalid("user_id")
	})
}

func TestUpdateChangesTheTitleOnly(t *testing.T) {
	eachSide(t, func(t *testing.T, base string) {
		client, fixture := tests.NewSeeded(t)
		hello := fixture.Posts[0]

		client.PatchJSON(fmt.Sprintf("%s/%d", base, hello.ID), map[string]any{"title": "Hello again"}).
			AssertOK().
			AssertJSONPath("title", "Hello again").
			AssertJSONPath("body", "First").
			AssertJSONPath("votes", 12)

		client.AssertDatabaseHas("posts", db.Values{
			"id":    hello.ID,
			"title": "Hello again",
			"body":  "First",
			"votes": 12,
		})

		client.PatchJSON(fmt.Sprintf("%s/%d", base, hello.ID), map[string]any{"title": ""}).
			AssertUnprocessable().
			AssertInvalid("title")

		client.PatchJSON(fmt.Sprintf("%s/%d", base, hello.ID+1_000_000), map[string]any{"title": "x"}).
			AssertNotFound()
	})
}

func TestDestroyDeletesThePostAndItsComments(t *testing.T) {
	eachSide(t, func(t *testing.T, base string) {
		client, fixture := tests.NewSeeded(t)
		hello := fixture.Posts[0]

		client.DeleteJSON(fmt.Sprintf("%s/%d", base, hello.ID)).AssertNoContent()

		client.AssertDatabaseMissing("posts", db.Values{"id": hello.ID})
		client.AssertDatabaseMissing("comments", db.Values{"post_id": hello.ID})

		client.DeleteJSON(fmt.Sprintf("%s/%d", base, hello.ID)).AssertNotFound()
	})
}
