package stacks

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/require"

	"kit.getarcane.app/sys/crypto"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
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
	fallback, review, err := reviewStackImport(t.Context(), incoming, nil, observed, wrongKey, "")
	require.NoError(t, err)
	require.Equal(t, "observed", review.Match)
	require.Contains(t, review.Differences, "web: image")
	require.Equal(t, []string{secret}, review.Outstanding)
	require.Equal(t, ciphertext, stackImportFiles(fallback.Files)[secret].Content)
	require.Equal(t, "known config", string(stackImportFiles(fallback.Files)[settings].Content))

	t.Setenv("SOPS_AGE_KEY", other.String())
	recovered, unlocked, err := reviewStackImport(t.Context(), incoming, nil, observed, key, other.Recipient().String())
	require.NoError(t, err)
	require.Empty(t, unlocked.Outstanding)
	require.NotEqual(t, review.Revision, unlocked.Revision)
	protected := stackImportFiles(recovered.Files)[secret].Content
	require.True(t, libswarm.IsEncryptedSourceFile(protected, secret))
	plaintext, err := libswarm.DecryptSourceFile(protected, secret)
	require.NoError(t, err)
	require.Equal(t, "fixture token", string(plaintext))
	require.Equal(t, ciphertext, incoming.Files[0].Content)

	saved := types.SwarmStackSource{
		ComposePath: incoming.ComposePath, ComposeContent: incoming.ComposeContent,
		Files: []types.SwarmSyncFile{{RelativePath: settings, Content: []byte("already saved")}},
	}
	recovered, existing, err := reviewStackImport(t.Context(), incoming, &saved, observed, nil, "")
	require.NoError(t, err)
	require.Equal(t, "saved", existing.Match)
	require.Equal(t, "already saved", string(stackImportFiles(recovered.Files)[settings].Content))

	_, unmatched, err := reviewStackImport(t.Context(), incoming, nil, nil, nil, "")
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
	outcome, err := service.runContinuousDeployment(ctx, "0", "demo")
	require.NoError(t, err)
	require.Equal(t, types.RunStatusSkipped, outcome.Status)
}

func TestReviewRepositoryImportRequiresOneServiceForIndependentSource(t *testing.T) {
	candidate := types.SwarmStackSource{
		ComposePath:     types.SwarmCDComposePath,
		ComposeContent:  "services: {web: {image: busybox}}",
		OverrideContent: "services: {worker: {image: busybox}}",
	}
	_, _, err := reviewStackImport(t.Context(), candidate, nil, nil, nil, "")
	require.NoError(t, err)

	candidate.ServiceSource = true
	_, _, err = reviewStackImport(t.Context(), candidate, nil, nil, nil, "")
	require.ErrorContains(t, err, "exactly one service")

	candidate.OverrideContent = ""
	_, _, err = reviewStackImport(t.Context(), candidate, nil, nil, nil, "")
	require.NoError(t, err)
}

func TestRepositoryImportSavesCiphertextWhenOnlyTheSourceIdentityIsAvailable(t *testing.T) {
	ctx := context.WithValue(t.Context(), middleware.ContextKeyUserPermissions, &authz.PermissionSet{Sudo: true})
	root := t.TempDir()
	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", root)
	t.Setenv("ARCANE_SWARM_SOPS_AGE_RECIPIENTS", "")
	t.Setenv("SOPS_AGE_KEY", "")
	t.Setenv("SOPS_AGE_KEY_FILE", filepath.Join(root, "empty-age-keys"))
	t.Setenv("SOPS_AGE_KEY_CMD", "")
	require.NoError(t, os.Unsetenv("SOPS_AGE_KEY_CMD"))
	db := setupSwarmServiceTestDB(t)
	settings, err := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, err)
	service, _ := newSharedStackTestService(t, db, settings)
	key, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	const secret = "secrets/repository-token"
	ciphertext, err := libswarm.EncryptSourceSecret([]byte("disposable test token"), secret, key.Recipient().String())
	require.NoError(t, err)
	candidate := types.SwarmStackSource{
		ComposePath: types.SwarmCDComposePath,
		ComposeContent: "services: {web: {image: busybox, secrets: [token]}}\n" +
			"secrets: {token: {file: ../secrets/repository-token}}\n",
		Files: []types.SwarmSyncFile{{RelativePath: secret, Content: ciphertext}},
	}
	request := types.StackImportReconciliation{Candidate: candidate, SOPSAgeIdentity: key.String()}
	review, err := service.ReconcileStackImport(ctx, "0", "repository-secret", request)
	require.NoError(t, err)
	request.ReviewRevision = review.Review.Revision
	saved, err := service.ReconcileStackImport(ctx, "0", "repository-secret", request)
	require.NoError(t, err)
	encoded, err := json.Marshal(review.Review)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"needsDeploymentKey":["secrets/repository-token"]`)
	require.Equal(t, []string{secret}, review.Review.Outstanding)
	require.True(t, stackImportFiles(saved.Source.Files)[secret].NeedsSOPSKey)
	onDisk, err := os.ReadFile(filepath.Join(root, "stacks", "repository-secret", secret))
	require.NoError(t, err)
	require.Equal(t, ciphertext, onDisk)

	crypto.InitEncryption(crypto.Config{EncryptionKey: "test-encryption-key-for-testing-32bytes-min", Environment: "test"})
	service.db = db
	require.NoError(t, db.AutoMigrate(&stackSharedInput{}, &stackInputBinding{}))
	created, err := service.EnsureClusterSOPSKey(ctx, "qa-cluster")
	require.NoError(t, err)
	require.True(t, created)
	createdAgain, err := service.EnsureClusterSOPSKey(ctx, "qa-cluster")
	require.NoError(t, err)
	require.False(t, createdAgain)
	registered, err := service.ListClusterSOPSKeys(ctx, "qa-cluster")
	require.NoError(t, err)
	require.Len(t, registered, 1)
	require.NotContains(t, registered, key.Recipient().String())

	request.ReviewRevision = ""
	review, err = service.ReconcileStackImport(ctx, "0", "generated-key", request)
	require.NoError(t, err)
	require.Empty(t, review.Review.Outstanding)
	request.ReviewRevision = review.Review.Revision
	_, err = service.ReconcileStackImport(ctx, "0", "generated-key", request)
	require.NoError(t, err)
	secretFile, err := service.ReadStackSourceSecret(ctx, "0", "generated-key", secret)
	require.NoError(t, err)
	require.Equal(t, "disposable test token", string(secretFile.Content))
}

func TestObservedImportOmitsDifferencesFromRuntimeRepresentation(t *testing.T) {
	incoming := types.SwarmStackSource{
		ComposePath: types.SwarmCDComposePath,
		ComposeContent: `services:
  app: {image: docker.io/library/busybox:1.37, deploy: {replicas: 1}, environment: {MODE: qa}}
  worker: {image: alpine:latest}
`,
	}
	observed := &types.SwarmObservedCompose{
		ComposeContent: `services:
  app: {image: 'busybox:1.37@sha256:0123456789', environment: [MODE=qa]}
  worker: {image: 'docker.io/library/alpine:latest@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'}
`,
	}
	_, review, err := reviewStackImport(t.Context(), incoming, nil, observed, nil, "")
	require.NoError(t, err)
	require.Equal(t, "observed", review.Match)
	require.Empty(t, review.Differences)
}

func TestClusterKeysUnlockMixedRecipientsAndProtectReplacement(t *testing.T) {
	crypto.InitEncryption(crypto.Config{EncryptionKey: "test-encryption-key-for-testing-32bytes-min", Environment: "test"})
	ctx := context.WithValue(t.Context(), middleware.ContextKeyUserPermissions, &authz.PermissionSet{Sudo: true})
	root := t.TempDir()
	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", root)
	t.Setenv("ARCANE_SWARM_SOPS_AGE_RECIPIENTS", "")
	t.Setenv("SOPS_AGE_KEY", "")
	t.Setenv("SOPS_AGE_KEY_FILE", filepath.Join(root, "empty-age-keys"))
	db := setupSwarmServiceTestDB(t)
	settings, err := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, err)
	service, _ := newSharedStackTestService(t, db, settings)
	service.db = db
	require.NoError(t, db.AutoMigrate(&stackSharedInput{}, &stackInputBinding{}))
	const firstPath = "secrets/first"
	const secondPath = "secrets/second"
	const replacementPath = "secrets/replacement"

	source := types.SwarmStackSource{
		ComposePath: types.SwarmCDComposePath,
		ComposeContent: "services: {web: {image: busybox, secrets: [first, second, replacement]}}\n" +
			"secrets: {first: {file: ../secrets/first}, second: {file: ../secrets/second}, replacement: {file: ../secrets/replacement}}\n",
	}
	for _, path := range []string{firstPath, secondPath} {
		key, keyErr := age.GenerateX25519Identity()
		require.NoError(t, keyErr)
		require.NoError(t, service.StoreClusterSOPSKey(ctx, "qa-cluster", key.String()))
		ciphertext, encryptErr := libswarm.EncryptSourceSecret([]byte(path), path, key.Recipient().String())
		require.NoError(t, encryptErr)
		source.Files = append(source.Files, types.SwarmSyncFile{RelativePath: path, Content: ciphertext})
	}
	keys, err := service.ListClusterSOPSKeys(ctx, "qa-cluster")
	require.NoError(t, err)
	require.Len(t, keys, 2)
	other, err := service.ListClusterSOPSKeys(ctx, "different-cluster")
	require.NoError(t, err)
	require.Empty(t, other)

	request := types.StackImportReconciliation{Candidate: source}
	result, err := service.ReconcileStackImport(ctx, "0", "mixed-keys", request)
	require.NoError(t, err)
	require.Equal(t, []string{replacementPath}, result.Review.Outstanding)
	request.ReviewRevision = result.Review.Revision
	request.SecretReplacements = map[string]string{"files/not-a-secret": "reject me"}
	_, err = service.ReconcileStackImport(ctx, "0", "mixed-keys", request)
	require.Error(t, err)

	request.SecretReplacements = map[string]string{replacementPath: "disposable replacement"}
	saved, err := service.ReconcileStackImport(ctx, "0", "mixed-keys", request)
	require.NoError(t, err)
	require.Empty(t, saved.Review.Outstanding)
	for path, want := range map[string]string{firstPath: firstPath, secondPath: secondPath, replacementPath: "disposable replacement"} {
		file, readErr := service.ReadStackSourceSecret(ctx, "0", "mixed-keys", path)
		require.NoError(t, readErr)
		require.Equal(t, want, string(file.Content))
		onDisk, diskErr := os.ReadFile(filepath.Join(root, "stacks", "mixed-keys", path))
		require.NoError(t, diskErr)
		require.True(t, libswarm.IsEncryptedSourceFile(onDisk, path))
		if original := stackImportFiles(source.Files)[path].Content; original != nil {
			require.Equal(t, original, onDisk)
		}
	}
}
