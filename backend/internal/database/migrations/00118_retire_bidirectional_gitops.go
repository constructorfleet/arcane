package migrations

import "github.com/pressly/goose/v3"

const retireBidirectionalGitOps = `
UPDATE projects SET gitops_managed_by = NULL
WHERE gitops_managed_by IN (SELECT id FROM gitops_syncs WHERE mode = 'bidirectional');

UPDATE webhooks SET enabled = FALSE
WHERE target_type = 'gitops' AND EXISTS (
	SELECT 1 FROM gitops_syncs
	WHERE gitops_syncs.id = webhooks.target_id
	AND gitops_syncs.environment_id = webhooks.environment_id
	AND gitops_syncs.mode = 'bidirectional'
);

UPDATE gitops_syncs SET auto_sync = FALSE, backup_on_save = FALSE
WHERE mode = 'bidirectional';
`

func init() {
	// A downgrade does not silently reattach sources or restart stopped jobs.
	goose.AddMigrationContext(run(retireBidirectionalGitOps, retireBidirectionalGitOps), run("SELECT 1;", "SELECT 1;"))
}
