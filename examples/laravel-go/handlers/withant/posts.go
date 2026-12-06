// Package withant serves /api/ant/posts with ant
// see handlers/withmodel/posts.go for the equivalent implementation with Laravel's model package.
package withant

import (
	"github.com/skudra-go/ant"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/antlaravel"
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

	page := r.Page(postinput.PerPage)

	posts, err := antlaravel.DB[models.AppDB](r).Posts.
		Where(ant.Gte(&models.Posts.Votes, filters.MinVotes)).
		IncludeOne(&models.Posts.User).
		Include(&models.Posts.Comments, byID).
		OrderByDesc(&models.Posts.Votes).
		ThenBy(&models.Posts.ID).
		NoTracking().
		Page(r, page.Number, page.Size)
	if err != nil {
		return antlaravel.Fail(err)
	}

	return web.JSON(pagination.New(posts.Items, int(posts.Total), page))
}

// Show returns one post with its author and its comments.
func Show(r *web.Request) *web.Response {
	posts := antlaravel.DB[models.AppDB](r).Posts.
		IncludeOne(&models.Posts.User).
		Include(&models.Posts.Comments, byID)

	post, err := antlaravel.FromRoute(r, posts, "post")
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

	post := &models.Post{
		UserID: input.UserID,
		Title:  input.Title,
		Body:   input.Body,
	}

	if err := antlaravel.DB[models.AppDB](r).Posts.Insert(r, post); err != nil {
		return antlaravel.Fail(err)
	}

	return web.Created(post)
}

// Update changes a post's title and nothing else.
func Update(r *web.Request) *web.Response {
	db := antlaravel.DB[models.AppDB](r)

	post, err := antlaravel.FromRoute(r, db.Posts.Query(), "post")
	if err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[postinput.Rename]()
	if err != nil {
		return web.Fail(err)
	}

	post.Title = input.Title

	if err := db.SaveChanges(r); err != nil {
		return antlaravel.Fail(err)
	}

	return web.JSON(post)
}

// Destroy deletes a post, and its comments with it.
func Destroy(r *web.Request) *web.Response {
	db := antlaravel.DB[models.AppDB](r)

	post, err := antlaravel.FromRoute(r, db.Posts.Query(), "post")
	if err != nil {
		return web.Fail(err)
	}

	if err := ant.Remove(r, db, post); err != nil {
		return antlaravel.Fail(err)
	}

	if err := db.SaveChanges(r); err != nil {
		return antlaravel.Fail(err)
	}

	return web.NoContent()
}

// byID orders the comments, so that both sides return them alike.
func byID(q *ant.Query[models.Comment]) *ant.Query[models.Comment] {
	return q.OrderBy(&models.Comments.ID)
}
