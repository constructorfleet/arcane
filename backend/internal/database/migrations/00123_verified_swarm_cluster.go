package migrations

import "github.com/pressly/goose/v3"

func init() {
	const up = "ALTER TABLE environments ADD COLUMN verified_swarm_cluster_id TEXT NOT NULL DEFAULT '';"
	const down = "ALTER TABLE environments DROP COLUMN verified_swarm_cluster_id;"
	goose.AddMigrationContext(run(up, up), run(down, down))
}
