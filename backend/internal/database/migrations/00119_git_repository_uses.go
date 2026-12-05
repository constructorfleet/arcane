package migrations

import "github.com/pressly/goose/v3"

func init() {
	const up = "ALTER TABLE git_repositories ADD COLUMN uses TEXT NOT NULL DEFAULT '[]';"
	const down = "ALTER TABLE git_repositories DROP COLUMN uses;"
	goose.AddMigrationContext(run(up, up), run(down, down))
}
