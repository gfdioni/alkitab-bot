package database

import (
	_ "embed"
)

// botSchemaSQL is the writable bot database schema.
//
// ponytail: go:embed can't reach outside its own package directory (no
// "../" patterns, and it also refuses symlinks), so this is a literal copy
// of sql/bot_schema.sql rather than a shared single source. If the two
// drift, sqlc generate + `go build` will fail loudly (unknown table/column)
// long before it reaches production, so drift gets caught fast. Revisit
// with a small go:generate copy step if this file changes often enough to
// be annoying; for a schema that changes rarely, keeping two copies in sync
// by hand is fine.
//
//go:embed bot_schema.sql
var botSchemaSQL string
