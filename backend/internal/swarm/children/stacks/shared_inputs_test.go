package stacks

import (
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
	git "github.com/go-git/go-git/v5"
	"github.com/stretchr/testify/require"

	"kit.getarcane.app/sys/crypto"

	"getarcane.dev/arcane/v3/internal/gitrepo"
	swarmlib "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

func TestSharedStackInputUpdatesInheritorsAndPreservesLocalOverride(t *testing.T) {
	t.Run("filesystem", func(t *testing.T) { verifySharedStackInputFanout(t, false) })
	t.Run("Git", func(t *testing.T) { verifySharedStackInputFanout(t, true) })
}

func verifySharedStackInputFanout(t *testing.T, useGit bool) {
	t.Helper()
	ctx := t.Context()
	crypto.InitEncryption(crypto.Config{EncryptionKey: "test-encryption-key-for-testing-32bytes-min", Environment: "test"})
	db := setupSwarmServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&stackSharedInput{}, &stackInputBinding{}))
	root := t.TempDir()
	var repo *git.Repository
	var repositories *gitrepo.GitRepositoryService
	if useGit {
		var remoteURL string
		root, remoteURL, repo = newManagedGitCheckout(t)
		require.NoError(t, db.AutoMigrate(&gitrepo.GitRepository{}))
		require.NoError(t, db.Create(&gitrepo.GitRepository{
			Name: "Managed Git fixture", URL: remoteURL, AuthType: "none", Enabled: true, Uses: []string{"storage"},
		}).Error)
		repositories = gitrepo.NewGitRepositoryService(db, t.TempDir(), nil, nil)
	}

	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", root)
	identity, identityErr := age.GenerateX25519Identity()
	require.NoError(t, identityErr)
	t.Setenv("ARCANE_SWARM_SOPS_AGE_RECIPIENTS", identity.Recipient().String())
	t.Setenv("SOPS_AGE_KEY", identity.String())
	settings, settingsErr := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, settingsErr)
	service := NewService(ServiceParams{DB: db, SettingsService: settings, GitRepositories: repositories})

	const configFile = "files/config"
	const secretFile = "secrets/credential"
	for _, name := range []string{"one", "two", "three"} {
		_, err := service.CreateStackSource(ctx, "0", name, types.SwarmStackSource{
			ComposePath: types.SwarmCDComposePath,
			ComposeContent: `services:
  app:
    image: alpine
    configs: [settings]
    secrets: [credential]
configs:
  settings:
    file: ../files/config
secrets:
  credential:
    file: ../secrets/credential
`,
		})
		require.NoError(t, err)
	}
	for _, input := range []types.StackSharedInputWrite{
		{Key: "config", Content: "initial config"},
		{Key: "credential", Secret: true, Content: "initial secret"},
	} {
		_, err := service.SaveSharedInput(ctx, "0", input)
		require.NoError(t, err)
	}
	for _, name := range []string{"one", "two", "three"} {
		for key, file := range map[string]string{"config": configFile, "credential": secretFile} {
			require.NoError(t, service.SaveInputBinding(ctx, "0", name, types.StackInputBindingWrite{Key: key, Path: file}))
		}
	}
	override := "local config"
	require.NoError(t, service.SaveInputBinding(ctx, "0", "two", types.StackInputBindingWrite{
		Key: "config", Path: configFile, Override: &override,
	}))

	service = NewService(ServiceParams{DB: db, SettingsService: settings, GitRepositories: repositories})
	_, updateErr := service.SaveSharedInput(ctx, "0", types.StackSharedInputWrite{Key: "config", Content: "updated config"})
	require.NoError(t, updateErr)
	_, rotateErr := service.SaveSharedInput(ctx, "0", types.StackSharedInputWrite{Key: "credential", Secret: true, Content: "updated secret"})
	require.NoError(t, rotateErr)

	for name, expected := range map[string]string{"one": "updated config", "two": "local config", "three": "updated config"} {
		directory := filepath.Join(root, "stacks", name)
		data, err := os.ReadFile(filepath.Join(directory, configFile))
		require.NoError(t, err)
		require.Equal(t, expected, string(data))
		ciphertext, err := os.ReadFile(filepath.Join(directory, secretFile))
		require.NoError(t, err)
		require.NotContains(t, string(ciphertext), "updated secret")
		plaintext, err := swarmlib.DecryptSourceFile(ciphertext, secretFile)
		require.NoError(t, err)
		require.Equal(t, "updated secret", string(plaintext))
	}

	require.NoError(t, service.SaveInputBinding(ctx, "0", "two", types.StackInputBindingWrite{Key: "config", Path: configFile}))
	resumed, resumeErr := os.ReadFile(filepath.Join(root, "stacks", "two", configFile))
	require.NoError(t, resumeErr)
	require.Equal(t, "updated config", string(resumed))
	if repo != nil {
		head, err := repo.Head()
		require.NoError(t, err)
		commit, err := repo.CommitObject(head.Hash())
		require.NoError(t, err)
		file, err := commit.File("stacks/two/" + configFile)
		require.NoError(t, err)
		content, err := file.Contents()
		require.NoError(t, err)
		require.Equal(t, "updated config", content)
	}
}

func TestSharedExternalSwarmObjectsKeepNamedReferencesAndRecoveryFiles(t *testing.T) {
	ctx := t.Context()
	crypto.InitEncryption(crypto.Config{EncryptionKey: "test-encryption-key-for-testing-32bytes-min", Environment: "test"})
	db := setupSwarmServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&stackSharedInput{}, &stackInputBinding{}))
	root := t.TempDir()
	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", root)
	identity, identityErr := age.GenerateX25519Identity()
	require.NoError(t, identityErr)
	t.Setenv("ARCANE_SWARM_SOPS_AGE_RECIPIENTS", identity.Recipient().String())
	t.Setenv("SOPS_AGE_KEY", identity.String())
	settings, settingsErr := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, settingsErr)
	service := NewService(ServiceParams{DB: db, SettingsService: settings})
	compose := `services:
  app:
    image: alpine
    configs: [settings]
    secrets: [credentials]
configs:
  settings:
    external: true
    name: shared-runtime-config
secrets:
  credentials:
    external: true
    name: shared-runtime-secret
`
	for _, input := range []types.StackSharedInputWrite{
		{Key: "config", Content: "config revision one"}, {Key: "secret", Secret: true, Content: "secret revision one"},
	} {
		_, err := service.SaveSharedInput(ctx, "0", input)
		require.NoError(t, err)
	}
	for _, independent := range []bool{false, true} {
		sourceContext := IndependentServiceSource(ctx, independent)
		_, err := service.CreateStackSource(sourceContext, "0", "same", types.SwarmStackSource{
			ComposePath: types.SwarmCDComposePath, ComposeContent: compose,
		})
		require.NoError(t, err)
		for key, external := range map[string]string{"config": "settings", "secret": "credentials"} {
			require.NoError(t, service.SaveInputBinding(sourceContext, "0", "same", types.StackInputBindingWrite{Key: key, ExternalKey: external}))
		}
	}
	override := "local service config"
	require.NoError(t, service.SaveInputBinding(IndependentServiceSource(ctx, true), "0", "same", types.StackInputBindingWrite{
		Key: "config", ExternalKey: "settings", Override: &override,
	}))
	result, updateErr := service.SaveSharedInput(ctx, "0", types.StackSharedInputWrite{Key: "config", Content: "config revision two"})
	require.NoError(t, updateErr)
	require.Len(t, result[0].Bindings, 2)
	require.Equal(t, "shared-runtime-config", result[0].Bindings[0].ExternalName)
	for directory, want := range map[string]string{"stacks": "config revision two", "services": override} {
		bundle := filepath.Join(root, directory, "same")
		config, err := os.ReadFile(filepath.Join(bundle, "files", "external", "shared-runtime-config"))
		require.NoError(t, err)
		require.Equal(t, want, string(config))
		file, err := os.ReadFile(filepath.Join(bundle, "secrets", "external", "shared-runtime-secret"))
		require.NoError(t, err)
		require.NotContains(t, string(file), "secret revision one")
		decoded, err := swarmlib.DecryptSourceFile(file, "shared-runtime-secret")
		require.NoError(t, err)
		require.Equal(t, "secret revision one", string(decoded))
		saved, err := os.ReadFile(filepath.Join(bundle, types.SwarmCDComposePath))
		require.NoError(t, err)
		require.Equal(t, compose, string(saved))
	}
}
