package router

import (
	"net/http"

	"azugo.io/azugo"

	"github.com/skudra-go/ant-examples/playground/services"
)

// CreateTask answers POST /projects/{id}/tasks.
func (r *router) CreateTask(ctx *azugo.Context) {
	projectID, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	var in services.NewTask
	if err := ctx.Body.JSON(&in); err != nil {
		badRequest(ctx, "invalid JSON")

		return
	}

	task, err := r.Services().Tasks.CreateTask(ctx, projectID, in)
	if err != nil {
		fail(ctx, err)

		return
	}

	reply(ctx, http.StatusCreated, task)
}

// Agenda answers GET /projects/{id}/agenda?cursor=...&size=20 with an
// ant.CursorPage, {"items":[...],"next":"..."}. Pass next back as the cursor.
func (r *router) Agenda(ctx *azugo.Context) {
	projectID, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	_, size, ok := paging(ctx)
	if !ok {
		return
	}

	cursor := ""

	if c := ctx.Query.StringOptional("cursor"); c != nil {
		cursor = *c
	}

	page, err := r.Services().Tasks.Agenda(ctx, projectID, cursor, size)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(page)
}

// UpdateTask answers PATCH /tasks/{id} with {"title":..., "status":...,
// "version": n}, n being the version the client read. A stale version is 409.
func (r *router) UpdateTask(ctx *azugo.Context) {
	id, ok := pathID(ctx, "id")
	if !ok {
		return
	}

	var change services.TaskChange
	if err := ctx.Body.JSON(&change); err != nil {
		badRequest(ctx, "invalid JSON")

		return
	}

	task, err := r.Services().Tasks.UpdateTask(ctx, id, change)
	if err != nil {
		fail(ctx, err)

		return
	}

	ctx.JSON(task)
}
