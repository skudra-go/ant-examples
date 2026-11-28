package router

import (
	"net/http"

	"azugo.io/azugo"

	"github.com/skudra-go/ant-examples/playground/services"
)

// GetUsers answers GET /users?page=1&size=20 with an ant.Page, which encodes as
// {"items":[...],"total":n,"number":1,"size":20}.
func (r *router) GetUsers(ctx *azugo.Context) {
	number, size, ok := paging(ctx)
	if !ok {
		return
	}

	page, err := r.Services().Users.ListUsers(ctx, number, size)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(page)
}

func (r *router) GetUser(ctx *azugo.Context) {
	id, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	user, err := r.Services().Users.GetUserByID(ctx, id)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(user)
}

// CreateUser answers POST /users with 201, 422 naming every invalid field, or
// 409 for an email that is taken.
func (r *router) CreateUser(ctx *azugo.Context) {
	var in services.NewUser
	if err := ctx.Body.JSON(&in); err != nil {
		badRequest(ctx, "invalid JSON")

		return
	}

	user, err := r.Services().Users.CreateUser(ctx, in)
	if err != nil {
		fail(ctx, err)

		return
	}

	reply(ctx, http.StatusCreated, user)
}

// paging reads ?page= and ?size=, from 1 and 20 by default, with at most 100 a page.
func paging(ctx *azugo.Context) (int, int, bool) {
	number, err := ctx.Query.IntOptional("page")
	if err != nil {
		badRequest(ctx, "page is not a number")

		return 0, 0, false
	}

	size, err := ctx.Query.IntOptional("size")
	if err != nil {
		badRequest(ctx, "size is not a number")

		return 0, 0, false
	}

	n, s := 1, 20

	if number != nil && *number > 0 {
		n = *number
	}

	if size != nil && *size > 0 {
		s = min(*size, 100)
	}

	return n, s, true
}
