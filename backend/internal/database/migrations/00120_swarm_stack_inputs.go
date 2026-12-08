package migrations

import "github.com/pressly/goose/v3"

func init() {
	const up = `
CREATE TABLE swarm_stack_shared_inputs (
    environment_id TEXT NOT NULL,
    key TEXT NOT NULL,
    content TEXT NOT NULL,
    secret BOOLEAN NOT NULL,
    PRIMARY KEY (environment_id, key)
);
CREATE TABLE swarm_stack_input_bindings (
    environment_id TEXT NOT NULL,
    stack TEXT NOT NULL,
    service_source BOOLEAN NOT NULL,
    path TEXT NOT NULL,
    input_key TEXT NOT NULL,
    overridden BOOLEAN NOT NULL,
    external_key TEXT NOT NULL,
    external_name TEXT NOT NULL,
    pending BOOLEAN NOT NULL,
    PRIMARY KEY (environment_id, stack, service_source, path),
    FOREIGN KEY (environment_id, input_key)
        REFERENCES swarm_stack_shared_inputs (environment_id, key) ON DELETE RESTRICT
);
CREATE INDEX swarm_stack_input_binding_input ON swarm_stack_input_bindings (environment_id, input_key);
`
	const down = `
DROP TABLE swarm_stack_input_bindings;
DROP TABLE swarm_stack_shared_inputs;
`
	goose.AddMigrationContext(run(up, up), run(down, down))
}
