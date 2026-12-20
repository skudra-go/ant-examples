package models

import (
	"context"

	"github.com/skudra-go/ant"
)

// Article is a post. Deleting one only marks it (DeletedAt), and ant hides
// marked rows from every query, join and relation until RestoreArticle
// brings one back.
type Article struct {
	ant.Base

	AuthorID    int64
	Slug        string
	Title       string
	Description string
	Body        string

	// Version is optimistic concurrency: ant adds it to the WHERE of every
	// update and delete, and SaveChanges returns ant.ErrConcurrency when the row
	// moved on since it was loaded.
	Version int64 `ant:"version"`

	// DeletedAt turns on soft deletes. It is also a global filter: queries add
	// "deleted_at IS NULL" by themselves.
	DeletedAt ant.DeletedAt

	Author      *User
	Tags        []Tag  // many-to-many through article_tags
	FavoritedBy []User // many-to-many through favorites

	// Computed fields are not columns. Query.With fills them with an
	// expression, here counts over FavoritedBy, in the same statement.
	Favorites         int64 `ant:"computed"`
	FavoritedByViewer int64 `ant:"computed"`
}

// Configure adds the index, keys and join tables.
func (Article) Configure(b *ant.ModelBuilder[Article]) {
	// A slug is unique among live articles only, so a deleted article's slug
	// can be used again, and the index stays small.
	b.Index(&Articles.Slug).Unique().Where("deleted_at IS NULL")

	// Lists are newest first.
	b.Index(&Articles.CreatedAt)

	// The key is AuthorID, not the ArticleID-style name ant would guess from
	// the *User field.
	b.BelongsTo(&Articles.Author).ForeignKey(&Articles.AuthorID).OnDelete(ant.Cascade)

	b.ManyToMany(&Articles.Tags).Through("article_tags")

	b.ManyToMany(&Articles.FavoritedBy).
		Through("favorites").
		PivotColumns("article_id", "user_id")
}

// RestoreArticle undoes the soft delete of the newest deleted article with
// this slug. It is not a route: the API has no such call, so this is for an
// operator, through cmd/restore. It returns ant.ErrNotFound when no deleted
// article has the slug, and a unique violation (ant.IsUniqueViolation) when a
// live article took the slug since.
func RestoreArticle(ctx context.Context, db *DB, slug string) error {
	gone, err := db.Articles.
		OnlyDeleted().
		NoTracking().
		Where(ant.Eq(&Articles.Slug, slug)).
		OrderByDesc(&Articles.DeletedAt).
		First(ctx)
	if err != nil {
		return err
	}

	_, err = db.Articles.
		Where(ant.Eq(&Articles.ID, gone.ID)).
		Restore(ctx)

	return err
}
