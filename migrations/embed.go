// Package migrations holds the numbered SQL files that build the database.
// They are embedded into the binary and run in order on startup by db.Migrate.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
