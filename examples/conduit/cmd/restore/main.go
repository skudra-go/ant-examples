// Command restore brings back an article that DELETE /api/articles/{slug}
// deleted:
//
//	go run ./cmd/restore my-article-slug
//
// The API deletes softly and has no route to undo it, because the spec has
// none. An operator runs this instead.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/database"
	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

func main() {
	err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "restore:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: restore <slug>")
	}

	ctx := context.Background()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = database.DefaultDSN
	}

	db, err := database.Open(ctx, dsn)
	if err != nil {
		return err
	}

	defer db.Close()

	err = models.RestoreArticle(ctx, db, args[0])

	switch {
	case errors.Is(err, ant.ErrNotFound):
		return fmt.Errorf("no deleted article has the slug %q", args[0])
	case ant.IsUniqueViolation(err):
		return fmt.Errorf("a live article already has the slug %q", args[0])
	case err != nil:
		return err
	}

	fmt.Printf("restored %s\n", args[0])

	return nil
}
