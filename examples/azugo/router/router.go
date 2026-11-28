package router

import app "github.com/skudra-go/ant-examples/playground"

type router struct {
	*app.App
}

func RegisterRoutes(app *app.App) *app.App {
	r := &router{
		App: app,
	}

	app.Get("/users", r.GetUsers)
	app.Get("/users/{id}", r.GetUser)
	app.Post("/users", r.CreateUser)
	app.Post("/users/{id}/projects", r.CreateProject)

	app.Get("/projects/{id}", r.GetProject)
	app.Post("/projects/{id}/tasks", r.CreateTask)
	app.Get("/projects/{id}/agenda", r.Agenda)
	app.Post("/projects/{id}/done", r.LogDone)
	app.Delete("/projects/{id}/done", r.ClearDone)
	app.Post("/projects/{id}/members", r.AddEveryone)

	app.Patch("/tasks/{id}", r.UpdateTask)

	return app
}
