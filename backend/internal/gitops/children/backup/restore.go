package backup

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"getarcane.dev/arcane/v3/internal/common"
	projectpkg "getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/gitutil"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

func (s *Service) RestoreCopy(ctx context.Context, record *projectpkg.GitOpsSync, request types.GitOpsBackupRestoreRequest, actor types.Actor) (*types.GitOpsBackupRestoreResponse, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" || name == record.ProjectName {
		return nil, common.Classify(common.ErrValidation, &types.FieldError{Field: "name", Err: errors.New("choose a new workload name")})
	}
	if record.Mode != types.GitOpsSyncModeBackup || record.Repository == nil || !record.Repository.Enabled {
		return nil, common.Classify(common.ErrBadRequest, errors.New("an enabled Git backup destination is required"))
	}
	root, err := normalizeRestoreRoot(record.BackupDirectory, record.ComposePath)
	if err != nil {
		return nil, err
	}
	repoPath, cleanup, err := s.cloneBackupBranch(ctx, record)
	defer cleanup()
	if err != nil {
		return nil, err
	}
	if repoPath == "" {
		return nil, common.Classify(common.ErrNotFound, errors.New("backup branch not found"))
	}
	if checkoutErr := s.repoService.CheckoutBranchRevision(ctx, repoPath, request.Revision); checkoutErr != nil {
		if errors.Is(checkoutErr, git.ErrInvalidCommit) {
			return nil, common.Classify(common.ErrValidation, checkoutErr)
		}
		return nil, checkoutErr
	}
	maxFiles, maxSize, _ := s.limits(ctx, record)
	files, err := git.CollectFiles(ctx, repoPath, []string{root}, git.CollectOptions{
		MaxFiles:     maxFiles,
		MaxTotalSize: maxSize,
		SkipDir:      projects.IsInternalScratchDirName,
		SkipFile:     func(name string) bool { return name == LegacyBackupManifestFileName },
	})
	if err != nil {
		return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("read backup files: %w", err))
	}
	entry := strings.TrimPrefix(record.ComposePath, root+"/")
	bundle := make([]projects.SyncFile, 0, len(files))
	var compose []byte
	for _, file := range files {
		relative, ok := strings.CutPrefix(file.Path, root+"/")
		if !ok {
			return nil, common.Classify(common.ErrBadRequest, errors.New("backup files must remain inside the backup directory"))
		}
		if relative == entry {
			compose = file.Content
		}
		bundle = append(bundle, projects.SyncFile{RelativePath: relative, Content: file.Content, Executable: file.Executable})
	}
	if len(compose) == 0 {
		return nil, common.Classify(common.ErrBadRequest, errors.New("the Compose entry point is missing from this backup revision"))
	}
	if IsSwarmTarget(record.TargetType) {
		if nameErr := swarm.ValidateStackName(name); nameErr != nil {
			return nil, common.Classify(common.ErrValidation, &types.FieldError{Field: "name", Err: nameErr})
		}
		source := types.SwarmStackSource{
			ComposePath: entry, ComposeContent: string(compose), ServiceSource: record.TargetType == SwarmServiceTarget,
		}
		for _, file := range bundle {
			if file.RelativePath != entry {
				source.Files = append(source.Files, types.SwarmSyncFile{RelativePath: file.RelativePath, Content: file.Content})
			}
		}
		restored, saveErr := s.swarmService.CreateStackSource(ctx, record.EnvironmentID, name, source)
		if saveErr != nil {
			return nil, saveErr
		}
		kind := "stack"
		if source.ServiceSource {
			kind = "service"
		}
		return &types.GitOpsBackupRestoreResponse{Name: restored.Name, Kind: kind}, nil
	}
	if record.EnvironmentID != "0" {
		return nil, common.Classify(common.ErrBadRequest, errors.New("restore requires the local Compose project store"))
	}
	options, err := projectpkg.ComposeImportOptions(name, entry, bundle, actor)
	if err != nil {
		return nil, err
	}
	restored, err := s.projectService.CreateProject(ctx, options)
	if err != nil {
		return nil, err
	}
	return &types.GitOpsBackupRestoreResponse{ID: restored.ID, Name: restored.Name, Kind: "compose"}, nil
}

func normalizeRestoreRoot(directory, compose string) (string, error) {
	root := path.Clean(directory)
	if root == "." || !filepath.IsLocal(root) || !strings.HasPrefix(path.Clean(compose), root+"/") || compose != path.Clean(compose) {
		return "", common.Classify(common.ErrValidation, errors.New("the backup has no scoped Compose entry point"))
	}
	return root, nil
}
