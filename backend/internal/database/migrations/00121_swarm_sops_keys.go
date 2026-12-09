package migrations

import "github.com/pressly/goose/v3"

func init() {
	const up = `
CREATE TABLE swarm_sops_keys (
    cluster_id TEXT NOT NULL,
    recipient TEXT NOT NULL,
    encrypted_identity TEXT NOT NULL,
    PRIMARY KEY (cluster_id, recipient)
);
`
	const down = "DROP TABLE swarm_sops_keys;"
	goose.AddMigrationContext(run(up, up), run(down, down))
}
