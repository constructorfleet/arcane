package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/gitrepo"
	projectpkg "getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/types/v3"
)

func (s *Service) ImportComposeSource(ctx context.Context, target *projectpkg.GitOpsSync, actor types.Actor, revision string) (*types.GitComposeSourceImportResponse, error) {
	if !filepath.IsLocal(target.ComposePath) || filepath.ToSlash(filepath.Clean(target.ComposePath)) != target.ComposePath {
		return nil, common.Classify(common.ErrBadRequest, errors.New("select a repository-relative Compose file"))
	}

	// Keep the layout when a repository explicitly places a nested bundle in projects/.
	entry := filepath.Base(target.ComposePath)
	if strings.HasSuffix("/"+target.ComposePath, "/"+types.SwarmCDComposePath) {
		target.TargetType = "swarm_stack"
		entry = types.SwarmCDComposePath
	}
	auth, err := s.repoService.GetAuthConfig(ctx, target.Repository)
	if err != nil {
		return nil, err
	}
	repoPath, err := s.repoService.Clone(ctx, target.Repository.URL, target.Branch, auth, 1)
	if err != nil {
		return nil, fmt.Errorf("clone Compose source: %w", err)
	}
	defer s.repoService.Discard(context.WithoutCancel(ctx), repoPath)
	if revisionErr := verifyDiscoveryRevision(repoPath, revision); revisionErr != nil {
		return nil, revisionErr
	}

	checkout, err := os.OpenRoot(repoPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = checkout.Close() }()
	if validationErr := gitrepo.ValidateRepositorySource(ctx, checkout, target.ComposePath, "project"); validationErr != nil {
		return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("validate project repository source: %w", validationErr))
	}

	files, err := s.walkAndParseSyncDirectory(ctx, target, repoPath)
	if err != nil {
		return nil, err
	}
	options, err := projectpkg.ComposeImportOptions(target.ProjectName, entry, files, actor)
	if err != nil {
		return nil, err
	}
	project, err := s.projectService.CreateProject(ctx, options)
	if err != nil {
		return nil, err
	}
	return &types.GitComposeSourceImportResponse{ID: project.ID, Name: project.Name}, nil
}
