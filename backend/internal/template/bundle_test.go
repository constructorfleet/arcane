package template

import (
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

func TestTypedTemplateBundle(t *testing.T) {
	t.Parallel()
	const compose = "services:\n  web:\n    image: busybox\nsecrets:\n  token:\n    file: ../files/token.yaml\n"
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	plaintext := []byte("token: test-fixture\n")
	ciphertext, err := swarm.EncryptSourceSecret(plaintext, "token.yaml", identity.Recipient().String())
	require.NoError(t, err)

	bundle := &types.TemplateBundle{
		ComposePath: "compose/compose.yaml",
		Files:       []types.SwarmSyncFile{{RelativePath: "files/token.yaml", Content: ciphertext}},
	}
	require.NoError(t, validateTemplateBundle("stack", compose, bundle))
	require.ErrorContains(t, validateTemplateBundle("other", compose, bundle), "unsupported template type")
	require.ErrorContains(t, validateTemplateBundle("service", "services: {web: {image: busybox}}", nil), "unsupported template type")

	bundle.Files[0].Content = plaintext
	require.ErrorContains(t, validateTemplateBundle("stack", compose, bundle), "must be SOPS encrypted")
	bundle.Files[0].RelativePath = "../token"
	require.ErrorContains(t, validateTemplateBundle("stack", compose, bundle), "invalid or duplicate")
}

func TestTypedTemplatePersistsBundle(t *testing.T) {
	ctx := t.Context()
	settings := minimalSettingsServiceForTest(t)
	require.NoError(t, settings.UpdateSetting(ctx, "templatesDirectory", t.TempDir()))
	service := &TemplateService{db: setupTemplateServiceTestDB(t), settingsService: settings}
	compose := "services:\n  web:\n    image: nginx:alpine\n"
	asset := &types.TemplateBundle{
		ComposePath:     "compose/compose.yaml",
		OverrideContent: "services:\n  web:\n    deploy:\n      replicas: 2\n",
		Files:           []types.SwarmSyncFile{{RelativePath: "files/sample.conf", Content: []byte("fixture")}},
	}
	template := &ComposeTemplate{Name: "Swarm stack", Kind: "stack", Content: compose, Bundle: asset}
	require.NoError(t, service.CreateTemplate(ctx, template))
	stored, err := service.GetTemplate(ctx, template.ID)
	require.NoError(t, err)
	output, err := templateDTO(ctx, stored)
	require.NoError(t, err)
	require.Equal(t, "stack", output.Kind)
	require.Equal(t, asset, output.Bundle)

	legacy := &ComposeTemplate{Name: "Existing Compose template", Content: compose}
	require.NoError(t, service.CreateTemplate(ctx, legacy))
	stored, err = service.GetTemplate(ctx, legacy.ID)
	require.NoError(t, err)
	require.Equal(t, "compose", stored.Kind)
	require.Nil(t, stored.Bundle)
}
