package router

import (
	"net/http"

	"azugo.io/azugo"

	"github.com/skudra-go/ant-examples/playground/services"
)

// CreateProject answers POST /users/{id}/projects.
func (r *router) CreateProject(ctx *azugo.Context) {
	ownerID, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	var in services.NewProject
	if err := ctx.Body.JSON(&in); err != nil {
		badRequest(ctx, "invalid JSON")

		return
	}

	project, err := r.Services().Projects.CreateProject(ctx, ownerID, in)
	if err != nil {
		fail(ctx, err)

		return
	}

	reply(ctx, http.StatusCreated, project)
}

// GetProject answers GET /projects/{id}, with the open tasks.
func (r *router) GetProject(ctx *azugo.Context) {
	id, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	project, err := r.Services().Projects.GetProject(ctx, id)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(project)
}

// LogDone answers POST /projects/{id}/done with {"title": "..."}.
func (r *router) LogDone(ctx *azugo.Context) {
	id, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	var in struct {
		Title string `json:"title"`
	}

	if err := ctx.Body.JSON(&in); err != nil {
		badRequest(ctx, "invalid JSON")

		return
	}

	task, err := r.Services().Projects.LogDone(ctx, id, in.Title)
	if err != nil {
		fail(ctx, err)

		return
	}

	reply(ctx, http.StatusCreated, task)
}

// ClearDone answers DELETE /projects/{id}/done.
func (r *router) ClearDone(ctx *azugo.Context) {
	id, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	n, err := r.Services().Projects.ClearDone(ctx, id)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(map[string]int64{"deleted": n})
}

// AddEveryone answers POST /projects/{id}/members.
func (r *router) AddEveryone(ctx *azugo.Context) {
	id, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	n, err := r.Services().Projects.AddEveryone(ctx, id)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(map[string]int64{"added": n})
}
