package httpapi_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

func articleBody(fields map[string]any) map[string]any {
	return map[string]any{"article": fields}
}

func tagsOf(res result, path ...any) []string {
	list, _ := res.at(path...).([]any)
	tags := make([]string, 0, len(list))

	for _, tag := range list {
		text, _ := tag.(string)
		tags = append(tags, text)
	}

	return tags
}

func TestCreateArticle(t *testing.T) {
	a := newAPI(t)
	token := a.register("ada")

	t.Run("creates an article with its tags", func(t *testing.T) {
		res := a.request(http.MethodPost, "/api/articles", token, articleBody(map[string]any{
			"title":       "How to Train Your Dragon",
			"description": "Ever wonder how?",
			"body":        "You have to believe",
			"tagList":     []string{"training", "dragons", "training"},
		})).is(t, http.StatusCreated)

		equal(t, "slug", res.text("article", "slug"), "how-to-train-your-dragon")
		equal(t, "title", res.text("article", "title"), "How to Train Your Dragon")
		equal(t, "body", res.text("article", "body"), "You have to believe")
		equal(t, "author", res.text("article", "author", "username"), "ada")
		equal(t, "favorited", res.at("article", "favorited"), false)
		equal(t, "favoritesCount", res.number("article", "favoritesCount"), 0.0)
		equal(t, "keys of article", res.size("article"), 10)
		equal(t, "keys of author", res.size("article", "author"), 4)

		equal(
			t,
			"createdAt is a date",
			len(res.text("article", "createdAt")),
			len("2026-01-02T03:04:05.000Z"),
		)

		equal(t, "ETag is sent", res.header.Get("ETag") != "", true)

		// Tags come back in name order, and a repeated tag is stored once.
		equal(t, "tagList", fmt.Sprint(tagsOf(res, "article", "tagList")), "[dragons training]")
	})

	t.Run("an article with no tagList has an empty one", func(t *testing.T) {
		res := a.request(http.MethodPost, "/api/articles", token, articleBody(map[string]any{
			"title":       "No tags",
			"description": "d",
			"body":        "b",
		})).is(t, http.StatusCreated)

		equal(t, "tagList length", res.size("article", "tagList"), 0)
	})

	t.Run("answers 401 without a token", func(t *testing.T) {
		a.request(http.MethodPost, "/api/articles", "", articleBody(map[string]any{"title": "x"})).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	rejected := []struct {
		name   string
		fields map[string]any
		field  string
		want   string
	}{
		{
			"blank title",
			map[string]any{"title": "", "description": "d", "body": "b"},
			"title",
			"can't be blank",
		},
		{
			"title with no letters",
			map[string]any{"title": "!!!", "description": "d", "body": "b"},
			"title",
			"is invalid",
		},
		{
			"missing description",
			map[string]any{"title": "t", "body": "b"},
			"description",
			"can't be blank",
		},
		{
			"missing body",
			map[string]any{"title": "t", "description": "d"},
			"body",
			"can't be blank",
		},
		{
			"blank tag",
			map[string]any{
				"title":       "t",
				"description": "d",
				"body":        "b",
				"tagList":     []string{"ok", " "},
			},
			"tagList",
			"can't contain a blank tag",
		},
	}

	for _, c := range rejected {
		t.Run("rejects "+c.name, func(t *testing.T) {
			a.request(http.MethodPost, "/api/articles", token, articleBody(c.fields)).
				hasError(t, http.StatusUnprocessableEntity, c.field, c.want)
		})
	}

	t.Run("gives a repeated title a slug of its own", func(t *testing.T) {
		first := a.publish(token, "Same Title")

		other := a.register("grace")

		res := a.request(http.MethodPost, "/api/articles", other, articleBody(map[string]any{
			"title":       "Same Title",
			"description": "d",
			"body":        "b",
		})).is(t, http.StatusCreated)

		equal(t, "first slug", first, "same-title")
		equal(t, "second slug", res.text("article", "slug"), "same-title-2")
	})
}

func TestGetArticle(t *testing.T) {
	a := newAPI(t)
	token := a.register("ben")
	slug := a.publish(token, "Readable", "go")

	t.Run("anyone can read it", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)

		equal(t, "title", res.text("article", "title"), "Readable")
		equal(t, "keys of article", res.size("article"), 10)
	})

	t.Run("answers 404 for a slug that does not exist", func(t *testing.T) {
		a.request(http.MethodGet, "/api/articles/no-such-article", "", nil).
			hasError(t, http.StatusNotFound, "article", "not found")
	})
}

func TestUpdateArticle(t *testing.T) {
	a := newAPI(t)
	token := a.register("cat")
	other := a.register("dan")
	slug := a.publish(token, "Original Title", "x-tag", "y-tag")

	put := func(token, slug string, fields map[string]any, extra ...string) result {
		return a.request(
			http.MethodPut,
			"/api/articles/"+slug,
			token,
			articleBody(fields),
			extra...)
	}

	t.Run("answers 401 without a token", func(t *testing.T) {
		put("", slug, map[string]any{"body": "x"}).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("answers 403 to a user who is not the author", func(t *testing.T) {
		put(other, slug, map[string]any{"body": "hijacked"}).
			hasError(t, http.StatusForbidden, "article", "forbidden")

		res := a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)

		equal(t, "body is unchanged", res.text("article", "body"), "Body of Original Title")
	})

	t.Run("answers 404 for a slug that does not exist", func(t *testing.T) {
		put(token, "no-such-article", map[string]any{"body": "x"}).
			hasError(t, http.StatusNotFound, "article", "not found")
	})

	t.Run("changes the body and keeps the tags", func(t *testing.T) {
		before := a.request(http.MethodGet, "/api/articles/"+slug, "", nil)

		// Times print to the millisecond, so let one pass.
		time.Sleep(5 * time.Millisecond)

		res := put(token, slug, map[string]any{"body": "Updated"}).is(t, http.StatusOK)

		equal(t, "body", res.text("article", "body"), "Updated")
		equal(t, "title", res.text("article", "title"), "Original Title")
		equal(t, "slug", res.text("article", "slug"), slug)
		equal(t, "tagList", fmt.Sprint(tagsOf(res, "article", "tagList")), "[x-tag y-tag]")
		equal(t, "createdAt", res.text("article", "createdAt"), before.text("article", "createdAt"))

		equal(
			t,
			"updatedAt moved",
			res.text("article", "updatedAt") != before.text("article", "updatedAt"),
			true,
		)

		equal(t, "keys of article", res.size("article"), 10)

		after := a.request(http.MethodGet, "/api/articles/"+slug, "", nil)

		equal(t, "body is saved", after.text("article", "body"), "Updated")
	})

	t.Run("replaces the tags, and an empty list removes them", func(t *testing.T) {
		res := put(
			token,
			slug,
			map[string]any{"tagList": []string{"z-tag", "x-tag"}},
		).is(t, http.StatusOK)

		equal(t, "tagList", fmt.Sprint(tagsOf(res, "article", "tagList")), "[x-tag z-tag]")

		res = put(token, slug, map[string]any{"tagList": []string{}}).is(t, http.StatusOK)

		equal(t, "tagList length", res.size("article", "tagList"), 0)

		res = a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)

		equal(t, "tags are gone", res.size("article", "tagList"), 0)
	})

	t.Run("a null tagList is an error", func(t *testing.T) {
		put(token, slug, map[string]any{"tagList": nil}).
			hasError(t, http.StatusUnprocessableEntity, "tagList", "can't be blank")
	})

	t.Run("rejects a blank title", func(t *testing.T) {
		put(token, slug, map[string]any{"title": ""}).
			hasError(t, http.StatusUnprocessableEntity, "title", "can't be blank")
	})

	t.Run("a new title makes a new slug", func(t *testing.T) {
		res := put(token, slug, map[string]any{"title": "Brand New Title"}).is(t, http.StatusOK)

		equal(t, "slug", res.text("article", "slug"), "brand-new-title")

		a.request(http.MethodGet, "/api/articles/"+slug, "", nil).
			hasError(t, http.StatusNotFound, "article", "not found")

		a.request(http.MethodGet, "/api/articles/brand-new-title", "", nil).
			is(t, http.StatusOK)

		slug = "brand-new-title"
	})

	t.Run("gives a title another article has a slug of its own", func(t *testing.T) {
		a.publish(other, "Dans Article")

		res := put(token, slug, map[string]any{"title": "Dans Article"}).is(t, http.StatusOK)

		equal(t, "slug", res.text("article", "slug"), "dans-article-2")
	})
}

// An update that carries the ETag it read fails when someone saved first.
func TestUpdateArticleConcurrency(t *testing.T) {
	a := newAPI(t)
	token := a.register("eve")
	slug := a.publish(token, "Contended")

	read := a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)
	stale := read.header.Get("ETag")

	equal(t, "ETag is sent", stale != "", true)

	put := func(body string, etag string) result {
		return a.request(
			http.MethodPut,
			"/api/articles/"+slug,
			token,
			articleBody(map[string]any{"body": body}),
			"If-Match",
			etag,
		)
	}

	t.Run("the first writer wins", func(t *testing.T) {
		res := put("first", stale).is(t, http.StatusOK)

		equal(t, "the ETag changed", res.header.Get("ETag") != stale, true)
	})

	t.Run("a writer with the old ETag gets 409", func(t *testing.T) {
		put("second", stale).
			hasError(t, http.StatusConflict, "article", "was changed by someone else")

		res := a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)

		equal(t, "the first write stands", res.text("article", "body"), "first")
	})

	t.Run("the current ETag works", func(t *testing.T) {
		current := a.request(http.MethodGet, "/api/articles/"+slug, "", nil).header.Get("ETag")

		put("third", current).is(t, http.StatusOK)
	})

	t.Run("an ETag that is not a version is a 422", func(t *testing.T) {
		put("fourth", `"abc"`).
			hasError(t, http.StatusUnprocessableEntity, "If-Match", "is invalid")
	})
}

func TestDeleteArticle(t *testing.T) {
	a := newAPI(t)
	token := a.register("fay")
	other := a.register("gus")
	slug := a.publish(token, "Short Lived")

	t.Run("answers 401 without a token", func(t *testing.T) {
		a.request(http.MethodDelete, "/api/articles/"+slug, "", nil).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("answers 403 to a user who is not the author", func(t *testing.T) {
		a.request(http.MethodDelete, "/api/articles/"+slug, other, nil).
			hasError(t, http.StatusForbidden, "article", "forbidden")
	})

	t.Run("answers 404 for a slug that does not exist", func(t *testing.T) {
		a.request(http.MethodDelete, "/api/articles/no-such-article", token, nil).
			hasError(t, http.StatusNotFound, "article", "not found")
	})

	t.Run("deletes the article", func(t *testing.T) {
		a.request(http.MethodDelete, "/api/articles/"+slug, token, nil).is(t, http.StatusNoContent)

		a.request(http.MethodGet, "/api/articles/"+slug, "", nil).
			hasError(t, http.StatusNotFound, "article", "not found")

		list := a.request(http.MethodGet, "/api/articles?author=fay", "", nil).is(t, http.StatusOK)

		equal(t, "articlesCount", list.number("articlesCount"), 0.0)
	})

	t.Run("a deleted slug can be used again", func(t *testing.T) {
		again := a.publish(token, "Short Lived")

		equal(t, "slug", again, slug)
	})
}

// Delete only marks the row, and RestoreArticle is the way back. It is not
// a route, so it is tested through the models package.
func TestRestoreArticle(t *testing.T) {
	a := newAPI(t)
	token := a.register("hal")
	slug := a.publish(token, "Comes Back", "kept-tag")

	a.request(http.MethodPost, "/api/articles/"+slug+"/comments", token, map[string]any{
		"comment": map[string]any{"body": "survives"},
	}).is(t, http.StatusCreated)

	a.request(http.MethodDelete, "/api/articles/"+slug, token, nil).is(t, http.StatusNoContent)
	a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusNotFound)
	a.request(http.MethodGet, "/api/articles/"+slug+"/comments", "", nil).is(t, http.StatusNotFound)

	t.Run("the row is still in the table", func(t *testing.T) {
		gone, err := a.db.Articles.OnlyDeleted().NoTracking().Count(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		equal(t, "deleted articles", gone >= 1, true)
	})

	t.Run("an article that was not deleted is not found", func(t *testing.T) {
		live := a.publish(token, "Still Here")

		err := models.RestoreArticle(t.Context(), a.db, live)

		equal(t, "ErrNotFound", errors.Is(err, ant.ErrNotFound), true)
	})

	t.Run("restores the article with its tags and comments", func(t *testing.T) {
		err := models.RestoreArticle(t.Context(), a.db, slug)
		if err != nil {
			t.Fatal(err)
		}

		res := a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)

		equal(t, "title", res.text("article", "title"), "Comes Back")
		equal(t, "tagList", fmt.Sprint(tagsOf(res, "article", "tagList")), "[kept-tag]")

		comments := a.request(http.MethodGet, "/api/articles/"+slug+"/comments", "", nil).
			is(t, http.StatusOK)

		equal(t, "comments", comments.size("comments"), 1)
	})
}

// A live article took the slug of a deleted one, so restoring it would break
// the unique index. The error says so. It is the last step of its test,
// because a unique violation ends the transaction the test runs in.
func TestRestoreArticleSlugTaken(t *testing.T) {
	a := newAPI(t)
	token := a.register("ivy")
	slug := a.publish(token, "Taken Over")

	a.request(http.MethodDelete, "/api/articles/"+slug, token, nil).is(t, http.StatusNoContent)
	a.publish(token, "Taken Over")

	err := models.RestoreArticle(t.Context(), a.db, slug)

	equal(t, "unique violation", ant.IsUniqueViolation(err), true)
}

func TestListArticles(t *testing.T) {
	a := newAPI(t)
	jo := a.register("jo")
	kim := a.register("kim")

	a.publish(jo, "Jo One", "list-tag")
	a.publish(jo, "Jo Two", "list-tag", "other-tag")
	a.publish(jo, "Jo Three")
	a.publish(kim, "Kim One", "list-tag")

	t.Run("lists newest first and leaves the body out", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles?author=jo", "", nil).is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 3.0)
		equal(t, "first", res.text("articles", 0, "title"), "Jo Three")
		equal(t, "last", res.text("articles", 2, "title"), "Jo One")
		equal(t, "keys of an item", res.size("articles", 0), 9)
		equal(t, "keys of the author", res.size("articles", 0, "author"), 4)
		equal(t, "body", res.at("articles", 0, "body"), nil)
		equal(t, "keys of the response", res.size(), 2)
	})

	t.Run("filters by tag", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles?tag=list-tag", "", nil).is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 3.0)

		// A filtered article still lists all of its tags.
		equal(
			t,
			"tagList",
			fmt.Sprint(tagsOf(res, "articles", 1, "tagList")),
			"[list-tag other-tag]",
		)
	})

	t.Run("filters by tag and author together", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles?tag=list-tag&author=kim", "", nil).
			is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 1.0)
		equal(t, "title", res.text("articles", 0, "title"), "Kim One")
	})

	t.Run("a filter that matches nothing lists nothing", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles?tag=no-such-tag", "", nil).
			is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 0.0)
		equal(t, "articles", res.size("articles"), 0)
	})

	t.Run("pages by limit and offset", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles?author=jo&limit=2", "", nil).
			is(t, http.StatusOK)

		equal(t, "items", res.size("articles"), 2)
		equal(t, "articlesCount counts all of them", res.number("articlesCount"), 3.0)

		res = a.request(http.MethodGet, "/api/articles?author=jo&limit=2&offset=2", "", nil).
			is(t, http.StatusOK)

		equal(t, "items on the last page", res.size("articles"), 1)
		equal(t, "title", res.text("articles", 0, "title"), "Jo One")

		res = a.request(http.MethodGet, "/api/articles?author=jo&offset=10", "", nil).
			is(t, http.StatusOK)

		equal(t, "items past the end", res.size("articles"), 0)
		equal(t, "articlesCount past the end", res.number("articlesCount"), 3.0)
	})

	t.Run("a limit above the maximum is lowered", func(t *testing.T) {
		a.request(http.MethodGet, "/api/articles?limit=100000", "", nil).is(t, http.StatusOK)
	})

	for _, query := range []string{"limit=0", "limit=-1", "limit=abc", "offset=-1", "offset=x"} {
		t.Run("rejects "+query, func(t *testing.T) {
			res := a.request(http.MethodGet, "/api/articles?"+query, "", nil).
				is(t, http.StatusUnprocessableEntity)

			equal(t, "keys of errors", res.size("errors"), 1)
		})
	}

	t.Run("shows what the viewer favorited", func(t *testing.T) {
		slug := slugOf("Jo Two")

		a.request(http.MethodPost, "/api/articles/"+slug+"/favorite", kim, nil).is(t, http.StatusOK)

		res := a.request(http.MethodGet, "/api/articles?favorited=kim", "", nil).
			is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 1.0)
		equal(t, "title", res.text("articles", 0, "title"), "Jo Two")
		equal(t, "favorited for kim's own list", res.at("articles", 0, "favorited"), false)

		res = a.request(http.MethodGet, "/api/articles?author=jo", kim, nil).is(t, http.StatusOK)

		equal(t, "favorited for kim", res.at("articles", 1, "favorited"), true)
		equal(t, "favoritesCount", res.number("articles", 1, "favoritesCount"), 1.0)
		equal(t, "not favorited", res.at("articles", 0, "favorited"), false)
	})

	t.Run("shows whom the viewer follows", func(t *testing.T) {
		a.request(http.MethodPost, "/api/profiles/jo/follow", kim, nil).is(t, http.StatusOK)

		res := a.request(http.MethodGet, "/api/articles?tag=list-tag", kim, nil).
			is(t, http.StatusOK)

		for i := range res.size("articles") {
			author := res.text("articles", i, "author", "username")
			following := res.at("articles", i, "author", "following")

			equal[any](t, "following "+author, following, author == "jo")
		}
	})

	t.Run("answers 401 to a bad token", func(t *testing.T) {
		a.request(http.MethodGet, "/api/articles", "garbage", nil).
			hasError(t, http.StatusUnauthorized, "token", "is invalid")
	})
}

func TestFeed(t *testing.T) {
	a := newAPI(t)
	me := a.register("lou")
	celeb := a.register("max")
	other := a.register("nia")

	t.Run("answers 401 without a token", func(t *testing.T) {
		a.request(http.MethodGet, "/api/articles/feed", "", nil).
			hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("is empty for a user who follows nobody", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles/feed", me, nil).is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 0.0)
		equal(t, "articles", res.size("articles"), 0)
		equal(t, "keys of the response", res.size(), 2)
	})

	a.request(http.MethodPost, "/api/profiles/max/follow", me, nil).is(t, http.StatusOK)

	a.publish(celeb, "Feed One")
	a.publish(celeb, "Feed Two")
	a.publish(other, "Not Followed")

	t.Run("has the articles of the users the caller follows", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles/feed", me, nil).is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 2.0)
		equal(t, "newest first", res.text("articles", 0, "title"), "Feed Two")
		equal(t, "author", res.text("articles", 0, "author", "username"), "max")
		equal(t, "following", res.at("articles", 0, "author", "following"), true)
		equal(t, "keys of an item", res.size("articles", 0), 9)
	})

	t.Run("pages by limit and offset", func(t *testing.T) {
		res := a.request(http.MethodGet, "/api/articles/feed?limit=1", me, nil).is(t, http.StatusOK)

		equal(t, "items", res.size("articles"), 1)
		equal(t, "articlesCount", res.number("articlesCount"), 2.0)

		res = a.request(http.MethodGet, "/api/articles/feed?limit=1&offset=1", me, nil).
			is(t, http.StatusOK)

		equal(t, "items", res.size("articles"), 1)
		equal(t, "title", res.text("articles", 0, "title"), "Feed One")
	})

	t.Run("loses an author when the caller unfollows", func(t *testing.T) {
		a.request(http.MethodDelete, "/api/profiles/max/follow", me, nil).is(t, http.StatusOK)

		res := a.request(http.MethodGet, "/api/articles/feed", me, nil).is(t, http.StatusOK)

		equal(t, "articlesCount", res.number("articlesCount"), 0.0)
	})
}

func TestFavorites(t *testing.T) {
	a := newAPI(t)
	author := a.register("oli")
	fan := a.register("pat")
	other := a.register("quin")
	slug := a.publish(author, "Liked")

	favorite := func(method, token string) result {
		return a.request(method, "/api/articles/"+slug+"/favorite", token, nil)
	}

	t.Run("answers 401 without a token", func(t *testing.T) {
		favorite(http.MethodPost, "").hasError(t, http.StatusUnauthorized, "token", "is missing")
		favorite(http.MethodDelete, "").hasError(t, http.StatusUnauthorized, "token", "is missing")
	})

	t.Run("answers 404 for an article that does not exist", func(t *testing.T) {
		a.request(http.MethodPost, "/api/articles/no-such-article/favorite", fan, nil).
			hasError(t, http.StatusNotFound, "article", "not found")
	})

	t.Run("favorites and unfavorites", func(t *testing.T) {
		res := favorite(http.MethodPost, fan).is(t, http.StatusOK)

		equal(t, "favorited", res.at("article", "favorited"), true)
		equal(t, "favoritesCount", res.number("article", "favoritesCount"), 1.0)

		// Favoriting twice counts once.
		res = favorite(http.MethodPost, fan).is(t, http.StatusOK)

		equal(
			t,
			"favoritesCount after a second favorite",
			res.number("article", "favoritesCount"),
			1.0,
		)

		res = favorite(http.MethodPost, other).is(t, http.StatusOK)

		equal(t, "favoritesCount with two fans", res.number("article", "favoritesCount"), 2.0)

		// Each viewer sees their own flag and the shared count.
		res = a.request(http.MethodGet, "/api/articles/"+slug, author, nil).is(t, http.StatusOK)

		equal(t, "favorited by the author", res.at("article", "favorited"), false)
		equal(t, "count seen by the author", res.number("article", "favoritesCount"), 2.0)

		res = favorite(http.MethodDelete, fan).is(t, http.StatusOK)

		equal(t, "favorited after unfavorite", res.at("article", "favorited"), false)
		equal(t, "favoritesCount after unfavorite", res.number("article", "favoritesCount"), 1.0)

		// Unfavoriting again is not an error.
		favorite(http.MethodDelete, fan).is(t, http.StatusOK)
	})
}

func TestLongTitleSlug(t *testing.T) {
	a := newAPI(t)
	token := a.register("rae")

	slug := a.publish(token, "  Hello,   World! 2026 -- edition  ")

	equal(t, "slug", slug, "hello-world-2026-edition")
	a.request(http.MethodGet, "/api/articles/"+slug, "", nil).is(t, http.StatusOK)
}
