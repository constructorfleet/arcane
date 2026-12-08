package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/osfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/plumbing/transport/server"
	"github.com/libtnb/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"kit.getarcane.app/mapping"
	"kit.getarcane.app/sys/crypto"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/event"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

func setupGitRepositoryServiceTest(t *testing.T) *GitRepositoryService {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.NewReplacer("/", "_", " ", "_").Replace(t.Name()))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&GitRepository{},
		&event.Event{},
		&settings.SettingVariable{},
	))
	// DeleteRepository only counts gitops_syncs rows; the model lives in the
	// project domain, which this package cannot import from an in-package test.
	require.NoError(t, db.Exec("CREATE TABLE IF NOT EXISTS gitops_syncs (id text PRIMARY KEY, repository_id text)").Error)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	crypto.InitEncryption(crypto.Config{
		EncryptionKey: "test-encryption-key-for-git-repos-32bytes-min",
		Environment:   "test",
	})

	wrappedDB := &database.DB{DB: db}
	settingsService, err := newSettingsServiceForTest(t, t.Context(), wrappedDB)
	require.NoError(t, err)

	eventService := event.NewEventService(wrappedDB, &config.Config{}, nil)

	return NewGitRepositoryService(wrappedDB, t.TempDir(), eventService, settingsService)
}

func newSettingsServiceForTest(t testing.TB, ctx context.Context, db *database.DB) (*settings.SettingsService, error) {
	t.Helper()
	svc, err := settings.NewSettingsService(settings.SettingsServiceParams{
		Ctx:    ctx,
		DB:     db,
		Config: &config.Config{},
		Env:    settings.Env{},
	})
	if err == nil {
		t.Cleanup(func() { require.NoError(t, svc.Stop(context.WithoutCancel(t.Context()))) })
	}
	return svc, err
}

func createGitRepositoryServiceTestRepo(t *testing.T, svc *GitRepositoryService, req types.GitRepository) *GitRepository {
	t.Helper()

	repo, err := svc.CreateRepository(t.Context(), req, nil, types.Actor{
		ID:       "admin-1",
		Username: "admin",
	})
	require.NoError(t, err)
	mapped, err := mapping.MapOne[*GitRepository, types.GitRepository](repo)
	require.NoError(t, err)
	assert.Equal(t, req.Token != "", mapped.HasToken)
	assert.Equal(t, req.SSHKey != "", mapped.HasSshKey)
	repositories, _, err := svc.GetRepositoriesPaginated(t.Context(), pagination.QueryParams{Limit: -1})
	require.NoError(t, err)
	require.Len(t, repositories, 1)
	assert.Equal(t, mapped.HasToken, repositories[0].HasToken)
	assert.Equal(t, mapped.HasSshKey, repositories[0].HasSshKey)
	return repo
}

func TestGitRepositoryService_UpdateRepository_RejectsURLChangeWhenStoredTokenWouldBeReused(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "prod-repo",
		URL:      "https://github.com/acme/private.git",
		AuthType: "http",
		Username: "deploy",
		Token:    "ghp_old_token",
	})

	_, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Request: types.GitRepository{
			URL: "https://attacker.tld/repo.git",
		},
		Submitted: map[string]bool{"url": true},
		Actor:     types.Actor{},
	})
	require.Error(t, err)

	require.ErrorIs(t, err, common.ErrValidation)
	fieldErr, ok := errors.AsType[*types.FieldError](err)
	require.True(t, ok)
	assert.Equal(t, "token", fieldErr.Field)
	assert.Contains(t, err.Error(), "repository URL")

	stored, loadErr := svc.GetRepositoryByID(t.Context(), repo.ID)
	require.NoError(t, loadErr)
	assert.Equal(t, "https://github.com/acme/private.git", stored.URL)
	assert.Equal(t, repo.Token, stored.Token)
}

func TestGitRepositoryService_UpdateRepository_RejectsURLChangeWhenStoredSSHKeyWouldBeReused(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "infra-repo",
		URL:      "git@github.com:acme/private.git",
		AuthType: "ssh",
		SSHKey:   "-----BEGIN OPENSSH PRIVATE KEY-----\nkey-material\n-----END OPENSSH PRIVATE KEY-----",
	})

	_, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Request: types.GitRepository{
			URL: "git@attacker.tld:acme/private.git",
		},
		Submitted: map[string]bool{"url": true},
		Actor:     types.Actor{},
	})
	require.Error(t, err)

	require.ErrorIs(t, err, common.ErrValidation)
	fieldErr, ok := errors.AsType[*types.FieldError](err)
	require.True(t, ok)
	assert.Equal(t, "sshKey", fieldErr.Field)
	assert.Contains(t, err.Error(), "repository URL")

	stored, loadErr := svc.GetRepositoryByID(t.Context(), repo.ID)
	require.NoError(t, loadErr)
	assert.Equal(t, "git@github.com:acme/private.git", stored.URL)
	assert.Equal(t, repo.SSHKey, stored.SSHKey)
}

func TestGitRepositoryService_UpdateRepository_RejectsURLChangeWhenStoredTokenAndSSHKeyWouldBeReused(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "hybrid-repo",
		URL:      "https://github.com/acme/private.git",
		AuthType: "http",
		Username: "deploy",
		Token:    "ghp_old_token",
		SSHKey:   "-----BEGIN OPENSSH PRIVATE KEY-----\nkey-material\n-----END OPENSSH PRIVATE KEY-----",
	})

	_, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Request: types.GitRepository{
			URL: "https://attacker.tld/repo.git",
		},
		Submitted: map[string]bool{"url": true},
		Actor:     types.Actor{},
	})
	require.Error(t, err)

	var apiErr *common.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, common.APIErrorCodeValidationError, apiErr.Code)
	assert.Contains(t, apiErr.Message, "repository URL")
	assert.Equal(t, map[string]any{"fields": []string{"sshKey", "token"}}, apiErr.Details)
}

func TestGitRepositoryService_UpdateRepository_AllowsURLChangeWhenTokenIsResupplied(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "prod-repo",
		URL:      "https://github.com/acme/private.git",
		AuthType: "http",
		Username: "deploy",
		Token:    "ghp_old_token",
	})

	updated, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Request: types.GitRepository{
			URL:   "https://github.com/acme/private-rotated.git",
			Token: "ghp_new_token",
		},
		Submitted: map[string]bool{"url": true, "token": true},
		Actor:     types.Actor{},
	})
	require.NoError(t, err)

	assert.Equal(t, "https://github.com/acme/private-rotated.git", updated.URL)
	decryptedToken, decryptErr := crypto.Decrypt(updated.Token)
	require.NoError(t, decryptErr)
	assert.Equal(t, "ghp_new_token", decryptedToken)
	mapped, err := mapping.MapOne[*GitRepository, types.GitRepository](updated)
	require.NoError(t, err)
	assert.True(t, mapped.HasToken)
	assert.False(t, mapped.HasSshKey)
}

func TestGitRepositoryService_UpdateRepository_AllowsURLChangeWhenTokenIsCleared(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "prod-repo",
		URL:      "https://github.com/acme/private.git",
		AuthType: "http",
		Username: "deploy",
		Token:    "ghp_old_token",
	})

	updated, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Request: types.GitRepository{
			URL:   "https://github.com/acme/public.git",
			Token: "",
		},
		Submitted: map[string]bool{"url": true, "token": true},
		Actor:     types.Actor{},
	})
	require.NoError(t, err)

	assert.Equal(t, "https://github.com/acme/public.git", updated.URL)
	assert.Empty(t, updated.Token)
	mapped, err := mapping.MapOne[*GitRepository, types.GitRepository](updated)
	require.NoError(t, err)
	assert.False(t, mapped.HasToken)
	assert.False(t, mapped.HasSshKey)
}

func TestGitRepositoryService_UpdateRepository_AllowsSameURLWithoutCredentialResupply(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "prod-repo",
		URL:      "https://github.com/acme/private.git",
		AuthType: "http",
		Username: "deploy",
		Token:    "ghp_old_token",
	})

	updated, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Request: types.GitRepository{
			URL:      "https://github.com/acme/private.git",
			Username: "deploy-bot",
		},
		Submitted: map[string]bool{"url": true, "username": true},
		Actor:     types.Actor{},
	})
	require.NoError(t, err)

	assert.Equal(t, "deploy-bot", updated.Username)
	decryptedToken, decryptErr := crypto.Decrypt(updated.Token)
	require.NoError(t, decryptErr)
	assert.Equal(t, "ghp_old_token", decryptedToken)
}

func TestGitRepositoryService_UpdateRepository_SetsAndClearsProvider(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	repo := createGitRepositoryServiceTestRepo(t, svc, types.GitRepository{
		Name:     "forge-repo",
		URL:      "https://git.example.com/acme/stacks.git",
		Provider: "gitea",
		AuthType: "none",
	})
	assert.Equal(t, "gitea", repo.Provider)

	updated, err := svc.UpdateRepository(t.Context(), repo.ID, RepositoryUpdate{
		Submitted: map[string]bool{"provider": true},
	})
	require.NoError(t, err)

	assert.Empty(t, updated.Provider)
}

func TestGitRepositoryService_PreviewsOnlyTextAtTheExpectedRevision(t *testing.T) {
	svc := setupGitRepositoryServiceTest(t)
	originalTransport := client.Protocols["http"]
	client.InstallProtocol("http", server.NewClient(server.NewFilesystemLoader(osfs.New("/"))))
	t.Cleanup(func() { client.InstallProtocol("http", originalTransport) })
	root := t.TempDir()
	checkout, err := gogit.PlainInit(root, false)
	require.NoError(t, err)
	worktree, err := checkout.Worktree()
	require.NoError(t, err)
	for name, content := range map[string]string{
		"public.txt": "repository fixture",
		".env":       "PASSWORD=fixture",
		"binary.bin": "binary\x00fixture",
		"large.txt":  strings.Repeat("x", 1024*1024+1),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
		_, err = worktree.Add(name)
		require.NoError(t, err)
	}
	require.NoError(t, os.Symlink("public.txt", filepath.Join(root, "link.txt")))
	_, err = worktree.Add("link.txt")
	require.NoError(t, err)
	revision, err := worktree.Commit("Initial fixture", &gogit.CommitOptions{
		Author: &object.Signature{Name: "Fixture", Email: "fixture@example.test", When: time.Now()},
	})
	require.NoError(t, err)
	head, err := checkout.Head()
	require.NoError(t, err)
	branch := head.Name().Short()

	repository := &GitRepository{Name: "Preview fixture", URL: "http://localhost" + filepath.Join(root, ".git"), AuthType: "none", Enabled: true}
	require.NoError(t, svc.db.WithContext(t.Context()).Create(repository).Error)

	listing, err := svc.BrowseFiles(t.Context(), repository.ID, RepositoryBrowseOptions{Branch: branch})
	require.NoError(t, err)
	require.Equal(t, revision.String(), listing.Revision)
	content, err := svc.ReadPreview(t.Context(), repository.ID, branch, listing.Revision, "public.txt")
	require.NoError(t, err)
	assert.Equal(t, "repository fixture", content)

	for _, filename := range []string{".env", "binary.bin", "large.txt", "link.txt", "../public.txt"} {
		_, err = svc.ReadPreview(t.Context(), repository.ID, branch, listing.Revision, filename)
		require.Error(t, err, filename)
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "public.txt"), []byte("updated fixture"), 0o600))
	_, err = worktree.Add("public.txt")
	require.NoError(t, err)
	_, err = worktree.Commit("Advance the branch", &gogit.CommitOptions{
		Author: &object.Signature{Name: "Fixture", Email: "fixture@example.test", When: time.Now()},
	})
	require.NoError(t, err)
	content, err = svc.ReadPreview(t.Context(), repository.ID, branch, listing.Revision, "public.txt")
	require.NoError(t, err)
	assert.Equal(t, "repository fixture", content)
	_, err = svc.ReadPreview(t.Context(), repository.ID, branch, strings.Repeat("a", 40), "public.txt")
	require.Error(t, err)
}
