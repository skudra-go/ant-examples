package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/withant"
	"app/handlers/withmodel"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	// The same five routes twice, under /api/model with Laravel's model
	// package and under /api/ant with ant, answering with the same JSON.
	route.Prefix("/model/posts").Name("model.posts.").Group(func(route *routing.Router) {
		route.Get("/", withmodel.Index).Name("index")
		route.Post("/", withmodel.Store).Name("store")
		route.Get("/{post}", withmodel.Show).Name("show")
		route.Patch("/{post}", withmodel.Update).Name("update")
		route.Delete("/{post}", withmodel.Destroy).Name("destroy")
	})

	route.Prefix("/ant/posts").Name("ant.posts.").Group(func(route *routing.Router) {
		route.Get("/", withant.Index).Name("index")
		route.Post("/", withant.Store).Name("store")
		route.Get("/{post}", withant.Show).Name("show")
		route.Patch("/{post}", withant.Update).Name("update")
		route.Delete("/{post}", withant.Destroy).Name("destroy")
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
