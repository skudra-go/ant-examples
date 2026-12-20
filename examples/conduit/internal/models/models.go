// Package models holds the structs ant maps to tables, the probes that name
// their columns, and the database type that ties them together. Nothing here
// knows about HTTP: the JSON the API speaks lives in internal/httpapi.
package models

import "github.com/skudra-go/ant"

// DB is the application's database: it embeds ant.Context and holds one
// ant.Table per model. ant.Open fills it in, once per process. A request works
// on ant.Session(db), which tracks what it loads (see internal/httpapi).
type DB struct {
	ant.Context

	Users    ant.Table[User]
	Articles ant.Table[Article]
	Comments ant.Table[Comment]
	Tags     ant.Table[Tag]
}

// Probes: one per model. &Articles.Slug names the articles.slug column, and a
// misspelled field does not compile.
var (
	Users    = ant.Fields[User]()
	Articles = ant.Fields[Article]()
	Comments = ant.Fields[Comment]()
	Tags     = ant.Fields[Tag]()
)
