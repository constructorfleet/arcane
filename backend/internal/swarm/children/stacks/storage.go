package stacks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/pkg/projects"
)

type (
	stackSourceLockKey struct{}

	gitSourceStore struct {
		auth         transport.AuthMethod
		repo         *git.Repository
		tree         *git.Worktree
		root         string
		branch       plumbing.ReferenceName
		remote       string
		upstream     plumbing.ReferenceName
		repositoryID string
	}
)

// Serialize manager reads, writes and deploys so each apply uses a complete saved revision.
func (s *Service) lockSource(ctx context.Context) (context.Context, func()) {
	if ctx.Value(stackSourceLockKey{}) == s {
		return ctx, func() {}
	}
	s.sourceMu.Lock()
	return context.WithValue(ctx, stackSourceLockKey{}, s), s.sourceMu.Unlock
}

// sourceScope resolves the cluster independently of the agent serving this request.
func (s *Service) sourceScope(ctx context.Context, environmentID string) (context.Context, error) {
	if s.resolveCluster == nil || environmentID == environment.LocalEnvironmentID || environmentID == "" {
		return ctx, nil
	}
	if _, scoped := ctx.Value(clusterSourceScopeKey{}).(string); scoped {
		return ctx, nil
	}
	clusterID, err := s.resolveCluster(ctx, environmentID)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, clusterSourceScopeKey{}, clusterID), nil
}

func sourceScopeID(ctx context.Context, environmentID string) string {
	clusterID, _ := ctx.Value(clusterSourceScopeKey{}).(string)
	return cmp.Or(clusterID, environmentID)
}

func (s *Service) sourceStore(ctx context.Context, environmentID string) (*gitSourceStore, error) {
	root, _ := s.stackSourceDirectories(ctx, environmentID)
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil, nil
		}
		return nil, err
	}
	repo, err := git.PlainOpen(root)
	if err != nil {
		return nil, fmt.Errorf("open managed Git storage: %w", err)
	}
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("read managed Git storage HEAD: %w", err)
	}
	if !head.Name().IsBranch() {
		return nil, errors.New("managed Git storage requires a checked-out branch")
	}
	tree, err := repo.Worktree()
	if err != nil {
		return nil, err
	}
	branch, err := repo.Branch(head.Name().Short())
	if err != nil || branch.Remote == "" || branch.Remote == "." || !branch.Merge.IsBranch() {
		return nil, common.Classify(common.ErrConflict, errors.New("managed Git storage requires a branch with a registered upstream remote"))
	}
	remote, err := repo.Remote(branch.Remote)
	if err != nil {
		return nil, fmt.Errorf("read managed Git storage upstream: %w", err)
	}
	urls := remote.Config().URLs
	if len(urls) != 1 {
		return nil, common.Classify(common.ErrConflict, errors.New("managed Git storage requires exactly one upstream URL"))
	}
	missingRegistration := common.Classify(common.ErrConflict, errors.New("register the Git checkout's upstream as an enabled Git repository with the Managed storage use"))
	if s.gitRepositories == nil {
		return nil, missingRegistration
	}
	record, err := s.gitRepositories.FindManagedStorageRepository(ctx, urls[0])
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, missingRegistration
	}
	authConfig, err := s.gitRepositories.GetAuthConfig(ctx, record)
	if err != nil {
		return nil, err
	}
	auth, err := s.gitRepositories.TransportAuth(ctx, urls[0], authConfig)
	if err != nil {
		return nil, err
	}
	return &gitSourceStore{
		repo: repo, tree: tree, root: root, branch: head.Name(),
		remote: branch.Remote, upstream: branch.Merge, repositoryID: record.ID, auth: auth,
	}, nil
}

func (s *gitSourceStore) refresh(ctx context.Context) error {
	if s == nil {
		return nil
	}
	status, err := s.tree.Status()
	if err != nil {
		return err
	}
	if !status.IsClean() {
		return errors.New("managed Git storage has uncommitted changes")
	}
	if s.remote == "" {
		return nil
	}
	err = s.tree.PullContext(ctx, &git.PullOptions{
		RemoteName: s.remote, ReferenceName: s.upstream, SingleBranch: true, Auth: s.auth,
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return fmt.Errorf("refresh managed Git storage: %w", err)
	}
	return nil
}

func (s *gitSourceStore) deployRevision() (string, error) {
	if s == nil {
		return "", nil
	}
	head, err := s.repo.Head()
	if err != nil {
		return "", err
	}
	if s.remote != "" {
		upstream, refErr := s.repo.Reference(plumbing.NewRemoteReferenceName(s.remote, s.upstream.Short()), true)
		if refErr != nil {
			return "", fmt.Errorf("read managed Git revision: %w", refErr)
		}
		if upstream.Hash() != head.Hash() {
			return "", errors.New("managed Git storage has unpublished changes")
		}
	}
	return head.Hash().String(), nil
}

func (s *gitSourceStore) save(ctx context.Context, directory string, files []projects.SyncFile) error {
	if s == nil {
		return nil
	}
	directory, err := filepath.Rel(s.root, directory)
	if err != nil || directory == "." || !filepath.IsLocal(directory) {
		return errors.New("stack bundle is outside the managed Git storage")
	}
	directory = filepath.ToSlash(directory)
	status, err := s.tree.Status()
	if err != nil {
		return err
	}
	for filename, file := range status {
		if !strings.HasPrefix(filename, directory+"/") {
			if file.Staging != git.Unmodified && file.Staging != git.Untracked {
				return errors.New("managed Git storage has unrelated staged changes")
			}
			continue
		}
		if file.Worktree == git.Deleted {
			if _, err = s.tree.Remove(filename); err != nil {
				return err
			}
		}
	}
	// Add the files written by this save explicitly. A .gitignore in the
	// managed checkout must not silently omit an encrypted backing file.
	for _, file := range files {
		filename := directory + "/" + filepath.ToSlash(filepath.Clean(file.RelativePath))
		if _, err = s.tree.Add(filename); err != nil {
			return err
		}
	}
	_, err = s.tree.Commit("Save HiveMind bundle "+directory, &git.CommitOptions{
		Author: &object.Signature{Name: "HiveMind", Email: "arcane@localhost", When: time.Now()},
	})
	if err != nil && !errors.Is(err, git.ErrEmptyCommit) {
		return fmt.Errorf("commit managed Git bundle: %w", err)
	}
	if s.remote == "" {
		return nil
	}
	err = s.repo.PushContext(ctx, &git.PushOptions{
		RemoteName: s.remote,
		Auth:       s.auth,
		RefSpecs:   []config.RefSpec{config.RefSpec(s.branch.String() + ":" + s.upstream.String())},
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return fmt.Errorf("publish managed Git bundle: %w", err)
	}
	return nil
}
