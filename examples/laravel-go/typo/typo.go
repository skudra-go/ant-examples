//go:build typo

package typo

import (
	"context"

	"github.com/skudra-go/ant"
	"go.laravel.com/model"

	"app/antlaravel"
	"app/models"
)

// WithModel compiles, and panics when it runs: posts has no column vots.
func WithModel(ctx context.Context) ([]models.Post, error) {
	return model.Query[models.Post]().
		WhereGe("vots", 10).
		With("coments").
		Get(ctx)
}

// WithAnt does not compile: Post has no field Vots and no field Coments.
func WithAnt(ctx context.Context) ([]*models.Post, error) {
	return antlaravel.DB[models.AppDB](ctx).Posts.
		Where(ant.Gte(&models.Posts.Vots, 10)).
		Include(&models.Posts.Coments).
		All(ctx)
}
