package migrations

import "github.com/pressly/goose/v3"

const (
	typedTemplatesUp = `
ALTER TABLE compose_templates ADD COLUMN kind TEXT NOT NULL DEFAULT 'compose';
ALTER TABLE compose_templates ADD COLUMN bundle TEXT;
`

	typedTemplatesDown = `
ALTER TABLE compose_templates DROP COLUMN bundle;
ALTER TABLE compose_templates DROP COLUMN kind;
`
)

func init() {
	goose.AddMigrationContext(run(typedTemplatesUp, typedTemplatesUp), run(typedTemplatesDown, typedTemplatesDown))
}
