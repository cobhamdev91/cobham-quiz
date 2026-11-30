// Package migrations embeds versioned SQL schema migration files.
package migrations

import "embed"

// Files embeds the SQL migration files for golang-migrate iofs loading.
//
//go:embed *.sql
var Files embed.FS

