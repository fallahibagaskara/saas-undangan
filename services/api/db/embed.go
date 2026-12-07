// Package db menanam (embed) file migrasi goose ke dalam binary,
// agar mode `migrate` tidak bergantung pada working directory saat deploy.
package db

import "embed"

// MigrationsFS berisi seluruh file SQL di folder migrations/.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
