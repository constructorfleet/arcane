package backup

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/gitrepo"
	"getarcane.dev/arcane/v3/pkg/gitutil"
	"getarcane.dev/types/v3"
)

func (s *Service) backupDestinationError(destination types.SystemBackupDestination) error {
	if destination != types.SystemBackupDestinationGit {
		return s.systemRecoveryError()
	}
	if s.config.AgentEnabled {
		return common.Classify(common.ErrConflict, errors.New("run Git system backups on the manager"))
	}
	if _, err := database.SystemDatabasePath(s.config.DatabaseURL); err != nil {
		return common.Classify(common.ErrConflict, err)
	}
	return nil
}

func (s *Service) systemGitRepository(ctx context.Context, id string) (*gitrepo.GitRepository, error) {
	if id == "" {
		return nil, common.Classify(common.ErrValidation, errors.New("select a Git backup repository"))
	}
	repository, err := s.gitRepositories.GetRepositoryByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !repository.Enabled || !slices.Contains(repository.Uses, "backup") {
		return nil, common.Classify(common.ErrValidation, errors.New("select an enabled repository registered for backups"))
	}
	return repository, nil
}

func (s *Service) prepareGitBackup(ctx context.Context, run *types.SystemBackupRun, request types.CreateSystemBackupRequest) error {
	if request.PolicyID != "" {
		return common.Classify(common.ErrValidation, errors.New("use a manual run for a Git system backup"))
	}
	repository, err := s.systemGitRepository(ctx, request.GitRepositoryID)
	if err != nil {
		return err
	}
	branch := strings.TrimSpace(request.GitBranch)
	if branch == "" {
		branch = "main"
	}
	if err = plumbing.NewBranchReferenceName(branch).Validate(); err != nil {
		return common.Classify(common.ErrValidation, fmt.Errorf("invalid Git backup branch: %w", err))
	}
	run.GitRepositoryID = repository.ID
	run.GitBranch = branch
	return nil
}

func (s *Service) createGitBackupPayload(ctx context.Context, key string) ([]byte, error) {
	db, err := s.sqlDB()
	if err != nil {
		return nil, err
	}
	return database.EncryptSystemDatabase(ctx, db, key)
}

func systemGitBackupPath(id string) string {
	return path.Join("system", id+".sqlite.gz.age")
}

func (s *Service) pushGitBackup(ctx context.Context, run *types.SystemBackupRun, key string) error {
	repository, err := s.systemGitRepository(ctx, run.GitRepositoryID)
	if err != nil {
		return err
	}
	auth, err := s.gitRepositories.GetAuthConfig(ctx, repository)
	if err != nil {
		return err
	}
	identity, err := s.gitRepositories.GetCommitIdentity(ctx, repository)
	if err != nil {
		return err
	}
	checkout, err := s.gitRepositories.CheckoutForWrite(ctx, repository.URL, run.GitBranch, auth)
	if err != nil {
		return err
	}
	defer s.gitRepositories.Discard(context.WithoutCancel(ctx), checkout.RepoPath)
	file := systemGitBackupPath(run.ID)
	// A durable job may resume after Git accepted the push but before the run was recorded.
	if s.gitRepositories.FileExists(ctx, checkout.RepoPath, file) {
		content, readErr := s.gitRepositories.ReadFile(ctx, checkout.RepoPath, file)
		if readErr != nil {
			return readErr
		}
		run.GitCommit, run.Size = checkout.HeadCommit, int64(len(content))
		return nil
	}
	ciphertext, err := s.createGitBackupPayload(ctx, key)
	if err != nil {
		return err
	}
	commit, _, err := s.gitRepositories.CommitAndPush(ctx, checkout, git.CommitRequest{
		Message:    "Back up HiveMind system database",
		AuthorName: identity.Name, AuthorEmail: identity.Email, SignKey: identity.SignKey,
		Files: []git.CommitFile{{Path: file, Content: ciphertext}},
	}, auth)
	if err != nil {
		return fmt.Errorf("push system backup to Git: %w", err)
	}
	run.GitCommit, run.Size = commit, int64(len(ciphertext))
	return nil
}

func (s *Service) stageGitRestore(ctx context.Context, run *types.SystemBackupRun, key string) error {
	if run.GitCommit == "" {
		return common.ErrSystemBackupNotRestorable
	}
	repository, err := s.systemGitRepository(ctx, run.GitRepositoryID)
	if err != nil {
		return err
	}
	auth, err := s.gitRepositories.GetAuthConfig(ctx, repository)
	if err != nil {
		return err
	}
	checkout, err := s.gitRepositories.Clone(ctx, repository.URL, run.GitBranch, auth, 0)
	if err != nil {
		return err
	}
	defer s.gitRepositories.Discard(context.WithoutCancel(ctx), checkout)
	if checkoutErr := s.gitRepositories.CheckoutBranchRevision(ctx, checkout, run.GitCommit); checkoutErr != nil {
		return checkoutErr
	}
	content, err := s.gitRepositories.ReadFile(ctx, checkout, systemGitBackupPath(run.ID))
	if err != nil {
		return err
	}
	return database.StageSystemRestore(ctx, s.config.DatabaseURL, database.SystemRestoreSource{
		Archive: strings.NewReader(content), RecoveryKey: key, Run: run,
	})
}
