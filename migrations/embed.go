package migrations

import "embed"

// Files contains the SQL migrations bundled with the application.
//
//go:embed *.sql
var Files embed.FS
