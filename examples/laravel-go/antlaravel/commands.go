package antlaravel

import (
	"context"
	"path/filepath"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect"
	"github.com/skudra-go/ant/migrate"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

// Folder is where ant's migrations live, beside Laravel's database/migrations.
const Folder = "database/ant"

// command runs one of ant's migrate commands that need no database, as a
// Laravel command: laravel ant:diff add_slug, or laravel ant:check in CI.
type command[DB any] struct {
	name        string
	description string
	dialect     dialect.Dialect
	options     []ant.Option
}

func (c *command[DB]) Name() string        { return c.name }
func (c *command[DB]) Description() string { return c.description }

func (c *command[DB]) Arguments() []laravel.Argument {
	if c.name != "ant:diff" {
		return nil
	}

	return []laravel.Argument{
		{
			Name:        "name",
			Description: "What the migration does, such as add_slug_to_posts",
			Required:    true,
		},
	}
}

func (c *command[DB]) Run(ctx context.Context, cons *console.Console) error {
	// ant's command is the part after "ant:".
	args := append([]string{c.name[len("ant:"):]}, cons.Args...)

	return migrate.Run[DB](
		ctx,
		c.dialect,
		args,
		migrate.Config{
			Dir:     filepath.Join(config.From(ctx).App.BasePath, Folder),
			Name:    migrate.Timestamped,
			Options: c.options,
		},
	)
}
