package models

import "github.com/skudra-go/ant"

// Comment belongs to an article and to the user who wrote it.
type Comment struct {
	ant.Base

	ArticleID int64
	AuthorID  int64
	Body      string

	Article *Article
	Author  *User
}

// Configure makes a comment go with its article or its author.
func (Comment) Configure(b *ant.ModelBuilder[Comment]) {
	b.BelongsTo(&Comments.Article).OnDelete(ant.Cascade)
	b.BelongsTo(&Comments.Author).ForeignKey(&Comments.AuthorID).OnDelete(ant.Cascade)
}
