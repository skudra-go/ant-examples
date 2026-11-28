// Package migrations holds the schema history that cmd/migrate writes with diff.
// It is embedded, so the migrate binary and the tests carry their own copy.
package migrations

import "embed"

//go:embed all:versions
var Files embed.FS
