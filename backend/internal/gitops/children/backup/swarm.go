package backup

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	projectpkg "getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/gitutil"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

const (
	SwarmStackTarget   = "swarm_stack"
	SwarmServiceTarget = "swarm_service"
)

func IsSwarmTarget(target string) bool {
	return target == SwarmStackTarget || target == SwarmServiceTarget
}

func (s *Service) configureSwarmBackup(ctx context.Context, request types.GitOpsSync, record *projectpkg.GitOpsSync) error {
	name := strings.TrimSpace(request.ProjectName)
	if err := swarm.ValidateStackName(name); err != nil {
		return common.Classify(common.ErrValidation, &types.FieldError{Field: "projectName", Err: err})
	}
	if request.ProjectID != nil || len(request.BackupPaths) > 0 || request.BackupOnSave {
		return common.Classify(common.ErrValidation, errors.New("managed Swarm backups include the whole saved bundle and support manual or interval runs"))
	}
	source, err := s.swarmService.GetStackSource(ctx, record.EnvironmentID, name, record.TargetType == SwarmServiceTarget)
	if err != nil {
		return fmt.Errorf("read saved Swarm bundle %q: %w", name, err)
	}
	record.ProjectName = name
	record.ComposePath = path.Join(record.BackupDirectory, source.ComposePath)
	record.BackupOnSave = false
	return nil
}

func (s *Service) snapshotSwarmBackup(ctx context.Context, record *projectpkg.GitOpsSync) (*backupSnapshot, error) {
	source, err := s.swarmService.GetStackSource(ctx, record.EnvironmentID, record.ProjectName, record.TargetType == SwarmServiceTarget)
	if err != nil {
		return nil, err
	}
	files := slices.Clone(source.Files)
	files = append(files, types.SwarmSyncFile{RelativePath: source.ComposePath, Content: []byte(source.ComposeContent)})
	if source.EnvContent != "" {
		files = append(files, types.SwarmSyncFile{RelativePath: path.Join(path.Dir(source.ComposePath), ".env"), Content: []byte(source.EnvContent)})
	}
	if source.OverrideContent != "" {
		files = append(files, types.SwarmSyncFile{
			RelativePath: path.Join(path.Dir(source.ComposePath), projects.DefaultComposeOverrideFileName),
			Content:      []byte(source.OverrideContent),
		})
	}

	maxFiles, maxSize, _ := s.limits(ctx, record)
	if maxFiles > 0 && len(files) > maxFiles {
		return nil, fmt.Errorf("file count exceeds %d: %w", maxFiles, git.ErrSelectionLimits)
	}
	snapshot := &backupSnapshot{files: make([]git.CommitFile, 0, len(files)), hashes: make(map[string]string, len(files))}
	var totalSize int64
	for _, file := range files {
		filename, pathErr := kit.NormalizeRelativePath(file.RelativePath)
		if pathErr != nil || filename != file.RelativePath || !inBackupScope(nil, true, filename) || snapshot.hashes[filename] != "" {
			return nil, fmt.Errorf("cannot back up %q: %w", file.RelativePath, git.ErrSelectionInvalid)
		}
		if strings.HasPrefix(filename, "secrets/") && !swarm.IsEncryptedSourceFile(file.Content, filename) {
			return nil, fmt.Errorf("secret file %q must be SOPS encrypted before backup: %w", filename, git.ErrSelectionInvalid)
		}
		totalSize += int64(len(file.Content))
		if maxSize > 0 && totalSize > maxSize {
			return nil, fmt.Errorf("total backup size exceeds %d bytes: %w", maxSize, git.ErrSelectionLimits)
		}
		snapshot.files = append(snapshot.files, git.CommitFile{Path: filename, Content: file.Content})
		snapshot.hashes[filename] = kit.SHA256Hex(file.Content) + BackupModeRegular
	}
	return snapshot, nil
}
