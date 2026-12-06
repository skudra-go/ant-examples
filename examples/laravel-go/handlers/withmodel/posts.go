// Package withmodel serves /api/model/posts with Laravel's model package.
// see handlers/withant/posts.go for the equivalent implementation with ant.
package withmodel

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/postinput"
	"app/models"
)

// Index lists the posts with at least min_votes votes, most voted first, a
// page at a time, each with its author and its comments.
func Index(r *web.Request) *web.Response {
	filters, err := r.Query[postinput.Filters]()
	if err != nil {
		return web.Fail(err)
	}

	posts, err := model.Query[models.Post]().
		WhereGe("votes", filters.MinVotes).
		With("user").
		WithQuery("comments", byID).
		OrderByDesc("votes").
		OrderBy("id").
		Paginate(r, r.Page(postinput.PerPage))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(posts)
}

// Show returns one post with its author and its comments.
func Show(r *web.Request) *web.Response {
	post, err := model.Query[models.Post]().
		With("user").
		WithQuery("comments", byID).
		FromRoute(r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}

// Store creates a post.
func Store(r *web.Request) *web.Response {
	input, err := r.Validate[postinput.Store]()
	if err != nil {
		return web.Fail(err)
	}

	post := models.Post{
		UserID: input.UserID,
		Title:  input.Title,
		Body:   input.Body,
	}

	if err := model.Create(r, &post); err != nil {
		return web.Fail(err)
	}

	return web.Created(post)
}

// Update changes a post's title and nothing else.
func Update(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[postinput.Rename]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &post, db.Values{"title": input.Title}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}

// Destroy deletes a post, and its comments with it.
func Destroy(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &post); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// byID orders the comments, so that both sides return them alike.
func byID(q *model.Builder[models.Comment]) *model.Builder[models.Comment] {
	return q.OrderBy("id")
}
