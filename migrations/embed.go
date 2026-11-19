// Package migrations embeds the goose SQL migrations so every binary can
// migrate its own database without the files on disk.
package migrations

import "embed"

// FS holds every migration file. Only *.sql files are embedded; goose
// ignores anything else anyway.
//
//go:embed *.sql
var FS embed.FS
