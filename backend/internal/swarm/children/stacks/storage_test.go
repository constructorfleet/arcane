package stacks

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/pkg/projects"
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
