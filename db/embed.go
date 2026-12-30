// Package db embeds the SQL migrations in the binary.
package db

import "embed"

// Migrations holds the goose files in migrations/.
//
//go:embed migrations/*.sql
var Migrations embed.FS
