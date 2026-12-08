package stacks

import (
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/require"

	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

func TestReviewStackImportRecoversFilesWithoutLosingCiphertext(t *testing.T) {
	repoKey, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	other, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	key, err := libswarm.ParseSourceAgeIdentity(repoKey.String())
	require.NoError(t, err)
	wrongKey, err := libswarm.ParseSourceAgeIdentity(other.String())
	require.NoError(t, err)

	const settings = "files/defaults"
	const secret = "secrets/isolated"
	ciphertext, err := libswarm.EncryptSourceSecret([]byte("fixture token"), secret, repoKey.Recipient().String())
	require.NoError(t, err)
	incoming := types.SwarmStackSource{
		ComposePath: types.SwarmCDComposePath,
		ComposeContent: `services:
  web:
    image: busybox:latest
configs:
  defaults:
    file: ../files/defaults
secrets:
  token:
    file: ../secrets/isolated
`,
		Files: []types.SwarmSyncFile{{RelativePath: secret, Content: ciphertext}},
	}
	observed := &types.SwarmObservedCompose{
		ComposeContent: "services: {web: {image: 'busybox:1.37'}}",
		OwnedConfigs: map[string]types.SwarmSyncFile{
			"defaults": {RelativePath: "files/observed", Content: []byte("known config")},
		},
	}
	fallback, review, err := reviewStackImport(incoming, nil, observed, wrongKey)
	require.NoError(t, err)
	require.Equal(t, "observed", review.Match)
	require.Contains(t, review.Differences, "web: image")
	require.Equal(t, []string{secret}, review.Outstanding)
	require.Equal(t, ciphertext, stackImportFiles(fallback.Files)[secret].Content)
	require.Equal(t, "known config", string(stackImportFiles(fallback.Files)[settings].Content))

	recovered, unlocked, err := reviewStackImport(incoming, nil, observed, key)
	require.NoError(t, err)
	require.Empty(t, unlocked.Outstanding)
	require.NotEqual(t, review.Revision, unlocked.Revision)
	require.Equal(t, "fixture token", string(stackImportFiles(recovered.Files)[secret].Content))
	require.Equal(t, ciphertext, incoming.Files[0].Content)

	saved := types.SwarmStackSource{
		ComposePath: incoming.ComposePath, ComposeContent: incoming.ComposeContent,
		Files: []types.SwarmSyncFile{{RelativePath: settings, Content: []byte("already saved")}},
	}
	recovered, existing, err := reviewStackImport(incoming, &saved, observed, nil)
	require.NoError(t, err)
	require.Equal(t, "saved", existing.Match)
	require.Equal(t, "already saved", string(stackImportFiles(recovered.Files)[settings].Content))

	_, unmatched, err := reviewStackImport(incoming, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, "new", unmatched.Match)
	require.Equal(t, []string{settings, secret}, unmatched.Outstanding)
}

func TestManualStackReleaseRejectsAndSkipsScheduledDeployments(t *testing.T) {
	ctx := t.Context()
	db := setupSwarmServiceTestDB(t)
	settings, err := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, err)
	require.NoError(t, settings.UpdateSettings(ctx, types.SettingsUpdate{"manualStackRelease": "true"}))
	service := NewService(ServiceParams{SettingsService: settings})

	err = service.SetContinuousDeployment(ctx, "0", "demo", types.SwarmStackContinuousDeployment{
		Enabled: true, IntervalMinutes: 1, ResolveImage: "always",
	})
	require.ErrorContains(t, err, "continuous deployments are disabled")
	outcome, err := service.runContinuousDeployment(ctx, "demo")
	require.NoError(t, err)
	require.Equal(t, types.RunStatusSkipped, outcome.Status)
}

func TestReviewRepositoryImportRequiresOneServiceForIndependentSource(t *testing.T) {
	candidate := types.SwarmStackSource{
		ComposePath:     types.SwarmCDComposePath,
		ComposeContent:  "services: {web: {image: busybox}}",
		OverrideContent: "services: {worker: {image: busybox}}",
	}
	_, _, err := reviewStackImport(candidate, nil, nil, nil)
	require.NoError(t, err)

	candidate.ServiceSource = true
	_, _, err = reviewStackImport(candidate, nil, nil, nil)
	require.ErrorContains(t, err, "exactly one service")

	candidate.OverrideContent = ""
	_, _, err = reviewStackImport(candidate, nil, nil, nil)
	require.NoError(t, err)
}
