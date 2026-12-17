// Package migrations holds the SQL migrations (goose format), compiled into
// the binaries so the database schema always matches the code.
package migrations

import "embed"

// FS contains the *.sql migration files.
//
//go:embed *.sql
var FS embed.FS
