package models

import (
	"time"

	"github.com/skudra-go/ant"
)

// Posts is the probe for Post.
var Posts = ant.Fields[Post]()

// Post is an article. Soft deleted, since comments and links outlive a change of
// heart. PublishedAt is nil for a draft.
type Post struct {
	Base
	AuthorID    int64         `json:"authorId"`
	Title       string        `json:"title"`
	Slug        string        `json:"slug" ant:"unique"`
	Body        string        `json:"body"`
	PublishedAt *time.Time    `json:"publishedAt,omitempty"`
	DeletedAt   ant.DeletedAt `json:"-"`

	Author   *User     `json:"-"`
	Tags     []Tag     `json:"-"`
	Comments []Comment `json:"-"`

	// CommentCount has no column. Queries fill it with ant.CountRelated.
	CommentCount int64 `json:"commentCount" ant:"computed"`
}

// Configure says what the struct cannot.
func (Post) Configure(b *ant.ModelBuilder[Post]) {
	// A string is a varchar(255) on MySQL unless the model says otherwise.
	b.Column(&Posts.Body).Type("longtext")

	b.BelongsTo(&Posts.Author).ForeignKey(&Posts.AuthorID)
	b.HasMany(&Posts.Comments).OnDelete(ant.Cascade)
	b.ManyToMany(&Posts.Tags).Through("post_tags")
	// MySQL has no partial index, so the condition every listing carries leads the key.
	b.Index(&Posts.DeletedAt).And(&Posts.PublishedAt).Name("posts_published_idx")
}
