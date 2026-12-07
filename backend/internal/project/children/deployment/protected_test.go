package deployment

import (
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	composetypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/stretchr/testify/require"

	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
)

func TestPrepareProjectDeploymentStagesProtectedFilesWithoutChangingSource(t *testing.T) {
	root := t.TempDir()
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	keys := filepath.Join(root, "age-key")
	require.NoError(t, os.WriteFile(keys, []byte(identity.String()+"\n"), 0o600))
	t.Setenv("SOPS_AGE_KEY_FILE", keys)
	t.Setenv("SOPS_AGE_KEY", "")

	secretPath := filepath.Join(root, "secret")
	configPath := filepath.Join(root, "config")
	protected, err := libswarm.EncryptSourceSecret([]byte("synthetic value"), secretPath, identity.Recipient().String())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(secretPath, protected, 0o600))
	require.NoError(t, os.WriteFile(configPath, []byte("plain config"), 0o600))

	newModel := func(readOnly bool) *composetypes.Project {
		return &composetypes.Project{
			Services: composetypes.Services{
				"app":   {ReadOnly: readOnly, Secrets: []composetypes.ServiceSecretConfig{{Source: "secret"}}},
				"other": {},
			},
			Secrets: composetypes.Secrets{"secret": {File: secretPath}},
			Configs: composetypes.Configs{"config": {File: configPath}},
		}
	}

	prepare := PrepareProjectDeployment(root)
	model := newModel(false)
	require.NoError(t, prepare(t.Context(), model))
	require.Empty(t, model.Secrets["secret"].Content)
	staged, err := os.ReadFile(model.Secrets["secret"].File)
	require.NoError(t, err)
	require.Equal(t, "synthetic value", string(staged))
	require.Equal(t, configPath, model.Configs["config"].File)
	require.Empty(t, model.Services["other"].Labels)
	firstRevision := model.Services["app"].Labels["app.getarcane.compose.protected-revision"]
	require.NotEmpty(t, firstRevision)
	require.NotContains(t, firstRevision, "synthetic")
	saved, err := os.ReadFile(secretPath)
	require.NoError(t, err)
	require.Equal(t, protected, saved)

	rotated, err := libswarm.EncryptSourceSecret([]byte("replacement"), secretPath, identity.Recipient().String())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(secretPath, rotated, 0o600))
	next := newModel(false)
	require.NoError(t, prepare(t.Context(), next))
	replacement, err := os.ReadFile(next.Secrets["secret"].File)
	require.NoError(t, err)
	require.Equal(t, "replacement", string(replacement))
	require.NotEqual(t, next.Secrets["secret"].File, model.Secrets["secret"].File)
	require.NotEqual(t, firstRevision, next.Services["app"].Labels["app.getarcane.compose.protected-revision"])
	require.NoError(t, prepare(t.Context(), newModel(true)))
}
