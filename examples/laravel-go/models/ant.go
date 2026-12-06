package models

import "github.com/skudra-go/ant"

// AppDB is ant's view of the database: one ant.Table per model. Laravel's
// model package never sees it. antlaravel fills it in on Laravel's own
// connection pool, and the ant:diff command reads it to write migrations.
type AppDB struct {
	ant.Context
	Users    ant.Table[User]
	Posts    ant.Table[Post]
	Comments ant.Table[Comment]
}

// Probes name columns for ant: &Posts.Votes is the posts.votes column, and a
// misspelled field does not compile.
var (
	Users    = ant.Fields[User]()
	Posts    = ant.Fields[Post]()
	Comments = ant.Fields[Comment]()
)

// Configure leaves the users table to Laravel. Its migration creates the
// table, and authentication reads it. ant still queries it and still points
// foreign keys at it.
func (User) Configure(b *ant.ModelBuilder[User]) {
	b.ExcludeFromMigrations()
}

// Configure adds what ant's migrations need beyond the struct: an index for
// the votes filter, and deletes that cascade the way Laravel's
// ForeignID(...).Constrained().CascadeOnDelete() would.
func (Post) Configure(b *ant.ModelBuilder[Post]) {
	b.Index(&Posts.Votes)
	b.BelongsTo(&Posts.User).OnDelete(ant.Cascade)
}

// Configure makes a comment go with its post or its author.
func (Comment) Configure(b *ant.ModelBuilder[Comment]) {
	b.BelongsTo(&Comments.Post).OnDelete(ant.Cascade)
	b.BelongsTo(&Comments.User).OnDelete(ant.Cascade)
}
