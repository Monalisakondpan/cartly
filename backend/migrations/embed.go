// Package migrations embeds the SQL migration files into the binary, so the
// server image needs no copy of this folder.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
