package stacks

import (
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"filippo.io/age"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/internal/gitrepo"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

func TestGitSourceStoreCommitsBackingFilesAndChecksPublishedRevision(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	repo, err := git.PlainInit(root, false)
	require.NoError(t, err)
	tree, err := repo.Worktree()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte("secrets/\n"), 0o600))
	_, err = tree.Add(".gitignore")
	require.NoError(t, err)
	initial, err := tree.Commit("Initialize", &git.CommitOptions{
		Author: &object.Signature{Name: "Fixture", Email: "fixture@example.invalid", When: time.Now()},
	})
	require.NoError(t, err)

	directory := filepath.Join(root, "stacks", "example")
	require.NoError(t, os.MkdirAll(filepath.Join(directory, "secrets"), 0o700))
	filePath := filepath.Join(directory, "secrets", "value")
	require.NoError(t, os.WriteFile(filePath, []byte("ciphertext fixture"), 0o600))
	store := &gitSourceStore{repo: repo, tree: tree, root: root}
	require.NoError(t, store.save(ctx, directory, []projects.SyncFile{{RelativePath: "secrets/value"}}))
	head, err := repo.Head()
	require.NoError(t, err)
	revision, err := repo.CommitObject(head.Hash())
	require.NoError(t, err)
	file, err := revision.File("stacks/example/secrets/value")
	require.NoError(t, err)
	content, err := file.Contents()
	require.NoError(t, err)
	require.Equal(t, "ciphertext fixture", content)

	store.remote = "origin"
	store.upstream = plumbing.NewBranchReferenceName("main")
	tracking := plumbing.NewRemoteReferenceName("origin", "main")
	require.NoError(t, repo.Storer.SetReference(plumbing.NewHashReference(tracking, initial)))
	_, err = store.deployRevision()
	require.ErrorContains(t, err, "unpublished changes")
	require.NoError(t, repo.Storer.SetReference(plumbing.NewHashReference(tracking, head.Hash())))
	published, err := store.deployRevision()
	require.NoError(t, err)
	require.Equal(t, head.Hash().String(), published)
}

func newManagedGitCheckout(t *testing.T) (checkout, remoteURL string, remote *git.Repository) {
	t.Helper()
	ctx := t.Context()
	seed := t.TempDir()
	seedRepo, err := git.PlainInitWithOptions(seed, &git.PlainInitOptions{
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("main")},
	})
	require.NoError(t, err)
	tree, err := seedRepo.Worktree()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(seed, "README.md"), []byte("fixture"), 0o600))
	_, err = tree.Add("README.md")
	require.NoError(t, err)
	_, err = tree.Commit("Initialize", &git.CommitOptions{
		Author: &object.Signature{Name: "Fixture", Email: "fixture@example.invalid", When: time.Now()},
	})
	require.NoError(t, err)
	upstreamRoot := t.TempDir()
	upstream := filepath.Join(upstreamRoot, "fixture.git")
	initRemote := exec.CommandContext(ctx, "git", "clone", "--bare", seed, upstream)
	output, err := initRemote.CombinedOutput()
	require.NoError(t, err, "%s", output)
	enablePush := exec.CommandContext(ctx, "git", "-C", upstream, "config", "http.receivepack", "true")
	output, err = enablePush.CombinedOutput()
	require.NoError(t, err, "%s", output)
	gitBinary, err := exec.LookPath("git")
	require.NoError(t, err)
	server := httptest.NewServer(&cgi.Handler{
		Path: gitBinary,
		Args: []string{"http-backend"},
		Env:  []string{"GIT_PROJECT_ROOT=" + upstreamRoot, "GIT_HTTP_EXPORT_ALL=1"},
	})
	t.Cleanup(server.Close)
	remote, err = git.PlainOpen(upstream)
	require.NoError(t, err)
	checkout = t.TempDir()
	remoteURL = server.URL + "/fixture.git"
	_, err = git.PlainClone(checkout, false, &git.CloneOptions{URL: remoteURL})
	require.NoError(t, err)

	return checkout, remoteURL, remote
}

func TestManagedStoragePublishesStackAndServiceBundles(t *testing.T) {
	ctx := t.Context()
	checkout, remoteURL, remote := newManagedGitCheckout(t)

	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", checkout)
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	t.Setenv("ARCANE_SWARM_SOPS_AGE_RECIPIENTS", identity.Recipient().String())
	db := setupSwarmServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&gitrepo.GitRepository{}))
	cfg, err := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, err)
	svc := NewService(ServiceParams{SettingsService: cfg, GitRepositories: gitrepo.NewGitRepositoryService(db, t.TempDir(), nil, cfg)})
	const compose = "services:\n  app:\n    image: busybox:1.37\n"
	const secret = "fixture private value"
	source := types.SwarmStackSource{
		ComposePath:    types.SwarmCDComposePath,
		ComposeContent: compose,
		Files: []types.SwarmSyncFile{
			{RelativePath: "files/message.txt", Content: []byte("fixture config")},
			{RelativePath: "secrets/token", Content: []byte(secret)},
		},
	}

	_, err = svc.CreateStackSource(ctx, "0", "qa-no-registration", source)
	require.ErrorContains(t, err, "Managed storage")
	require.NoDirExists(t, filepath.Join(checkout, "stacks", "qa-no-registration"))

	record := gitrepo.GitRepository{Name: "Fixture", URL: remoteURL, AuthType: "none", Enabled: true, Uses: []string{"import"}}
	require.NoError(t, db.Create(&record).Error)
	_, err = svc.storageInventory(ctx, "0")
	require.ErrorContains(t, err, "Managed storage")
	require.NoError(t, db.Model(&record).Update("enabled", false).Error)
	require.NoError(t, db.Model(&record).Updates(&gitrepo.GitRepository{Uses: []string{"storage"}}).Error)
	_, err = svc.storageInventory(ctx, "0")
	require.ErrorContains(t, err, "Managed storage")
	require.NoError(t, db.Model(&record).Update("enabled", true).Error)
	// An import registration for the same URL must not take precedence over the storage record.
	importOnly := gitrepo.GitRepository{Name: "Import fixture", URL: remoteURL, AuthType: "none", Enabled: true, Uses: []string{"import"}}
	require.NoError(t, db.Create(&importOnly).Error)

	inventory, err := svc.storageInventory(ctx, "0")
	require.NoError(t, err)
	require.Equal(t, record.ID, inventory.RepositoryID)
	require.Equal(t, "git", inventory.Backend)

	_, err = svc.CreateStackSource(ctx, "0", "qa-stack", source)
	require.NoError(t, err)
	_, err = svc.CreateStackSource(IndependentServiceSource(ctx, true), "0", "qa-service", source)
	require.NoError(t, err)

	head, err := remote.Head()
	require.NoError(t, err)
	published, err := remote.CommitObject(head.Hash())
	require.NoError(t, err)
	for _, dir := range []string{"stacks/qa-stack/", "services/qa-service/"} {
		for _, path := range []string{"compose/compose.yml", "files/message.txt", "secrets/token"} {
			file, readErr := published.File(dir + path)
			require.NoError(t, readErr)
			body, readErr := file.Contents()
			require.NoError(t, readErr)
			switch path {
			case "compose/compose.yml":
				require.Equal(t, compose, body)
			case "files/message.txt":
				require.Equal(t, "fixture config", body)
			default:
				require.Contains(t, body, "ENC[")
				require.NotContains(t, body, secret)
			}
		}
	}
}

func TestManagedStorageListsBundlesAddedToItsGitBranch(t *testing.T) {
	ctx := t.Context()
	checkout, remoteURL, _ := newManagedGitCheckout(t)
	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", checkout)
	db := setupSwarmServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&gitrepo.GitRepository{}))
	cfg, err := newSettingsServiceForSwarmTest(t, ctx, db)
	require.NoError(t, err)
	svc := NewService(ServiceParams{SettingsService: cfg, GitRepositories: gitrepo.NewGitRepositoryService(db, t.TempDir(), nil, cfg)})
	record := gitrepo.GitRepository{Name: "Fixture", URL: remoteURL, AuthType: "none", Enabled: true, Uses: []string{"storage"}}
	require.NoError(t, db.Create(&record).Error)

	writer := t.TempDir()
	repository, err := git.PlainClone(writer, false, &git.CloneOptions{URL: remoteURL})
	require.NoError(t, err)
	const source = "stacks/existing/compose/compose.yml"
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(writer, source)), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(writer, source), []byte("services:\n  app:\n    image: busybox:1.37\n"), 0o600))
	tree, err := repository.Worktree()
	require.NoError(t, err)
	_, err = tree.Add(source)
	require.NoError(t, err)
	_, err = tree.Commit("Save existing bundle", &git.CommitOptions{
		Author: &object.Signature{Name: "Fixture", Email: "fixture@example.invalid", When: time.Now()},
	})
	require.NoError(t, err)
	require.NoError(t, repository.PushContext(ctx, &git.PushOptions{}))
	require.NoFileExists(t, filepath.Join(checkout, source))

	inventory, err := svc.storageInventory(ctx, "0")
	require.NoError(t, err)
	require.Equal(t, []string{"existing"}, inventory.Stacks)
	require.FileExists(t, filepath.Join(checkout, source))
}
