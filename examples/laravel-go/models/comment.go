package models

import "time"

// Comment belongs to a post and to the user who wrote it.
type Comment struct {
	ID        int64     `json:"id"`
	PostID    int64     `json:"post_id"`
	UserID    int64     `json:"user_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Post *Post `json:"post,omitzero" model:"belongs_to"`
	User *User `json:"user,omitzero" model:"belongs_to"`
}
