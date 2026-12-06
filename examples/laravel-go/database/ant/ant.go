// Package ant embeds the migrations that laravel ant:diff writes from the
// models, so that laravel migrate, and the test database, run them with
// database/migrations.
package ant

import "embed"

// Files holds the versions folder.
//
//go:embed all:versions
var Files embed.FS
