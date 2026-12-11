package migrations

import "github.com/pressly/goose/v3"

func init() {
	const up = `
ALTER TABLE system_backup_runs ADD COLUMN git_repository_id TEXT NOT NULL DEFAULT '';
ALTER TABLE system_backup_runs ADD COLUMN git_branch TEXT NOT NULL DEFAULT '';
ALTER TABLE system_backup_runs ADD COLUMN git_commit TEXT NOT NULL DEFAULT '';
`
	const down = `
ALTER TABLE system_backup_runs DROP COLUMN git_commit;
ALTER TABLE system_backup_runs DROP COLUMN git_branch;
ALTER TABLE system_backup_runs DROP COLUMN git_repository_id;
`
	goose.AddMigrationContext(run(up, up), run(down, down))
}
