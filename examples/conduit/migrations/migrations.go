// Package migrations embeds the SQL files that cmd/migrate diff writes, so the
// server applies them from its own binary.
package migrations

import "embed"

// Files holds the versions folder: one plain SQL file per change, and the
// snapshot of the schema that the next diff starts from.
//
//go:embed all:versions
var Files embed.FS
