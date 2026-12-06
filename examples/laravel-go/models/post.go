package models

import "time"

// Post is one struct for both libraries. Laravel's model package reads the
// db and model tags, ant reads none of them, and both name the table posts
// and each column after its field in snake case. The ant-only parts live in
// models/ant.go.
type Post struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Votes     int64     `json:"votes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	User     *User     `json:"user,omitzero" model:"belongs_to"`
	Comments []Comment `json:"comments,omitzero" model:"has_many"`
}
