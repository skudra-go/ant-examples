// Package migrations holds the schema history that cmd/migrate writes with
// diff. It is embedded, so the migrate and server binaries and the tests carry
// their own copy and need no files beside them.
package migrations

import "embed"

// Files holds the migration folder: versions/ with the SQL files and the
// snapshot that diff compares the models with.
//
//go:embed all:versions
var Files embed.FS
