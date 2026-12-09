package migrations

import "embed"

//go:embed mysql/*.sql clickhouse/*.sql seeds/*.json.zst
var FS embed.FS
