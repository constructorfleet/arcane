package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"kit.getarcane.app/acfs"

	"getarcane.dev/arcane/v3/internal/common"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

func protectedProjectSecretPath(path string) bool {
	return filepath.IsLocal(path) && strings.HasPrefix(filepath.ToSlash(filepath.Clean(path)), "secrets/")
}

func (s *ProjectService) protectProjectUploads(ctx context.Context, root acfs.Root, changes []types.WorkspaceFileChange, uploads map[int][]byte) (map[int][]byte, error) {
	recipients := s.settingsService.GetStringSetting(ctx, "swarmSopsAgeRecipients")
	result := maps.Clone(uploads)
	for _, change := range changes {
		if change.UploadIndex == nil || !filepath.IsLocal(change.RelativePath) {
			continue
		}
		if change.Operation != types.FileOpCreateFile && change.Operation != types.FileOpUpdateFile {
			continue
		}
		id := *change.UploadIndex
		value, ok := uploads[id]
		if !ok {
			continue
		}
		path := filepath.ToSlash(filepath.Clean(change.RelativePath))
		protect := recipients != "" && protectedProjectSecretPath(path)
		if !protect && change.Operation == types.FileOpUpdateFile {
			existing, err := root.ReadFile(ctx, "/"+path)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("inspect existing input protection: %w", err)
			}
			protect = libswarm.IsEncryptedSourceFile(existing, path)
		}
		if protect {
			encrypted, err := libswarm.EncryptSourceSecret(value, path, recipients)
			if err != nil {
				return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("could not protect %s: %w", path, err))
			}
			result[id] = encrypted
		}
	}
	return result, nil
}

func projectWorkspaceProtectedView(file *types.WorkspaceFileContent, reveal bool) error {
	encrypted := file.Content != "" && libswarm.IsEncryptedSourceFile([]byte(file.Content), file.RelativePath)
	file.Protected = encrypted || protectedProjectSecretPath(file.RelativePath)
	if !file.Protected {
		return nil
	}
	if !reveal {
		if !encrypted {
			file.Content = ""
		}
		file.PreviewData = ""
		return nil
	}
	if file.ReadOnlyReason != "" && file.ReadOnlyReason != types.FileReadOnlyGitOpsManaged && file.Content == "" {
		return common.Classify(common.ErrBadRequest, errors.New("this protected file cannot be revealed as text"))
	}
	data, err := libswarm.DecryptSourceFile([]byte(file.Content), file.RelativePath)
	if err != nil {
		return common.Classify(common.ErrBadRequest, err)
	}
	if !utf8.Valid(data) || bytes.ContainsRune(data, '\x00') {
		return common.Classify(common.ErrBadRequest, errors.New("protected binary files cannot be revealed as text"))
	}
	file.Content = string(data)
	return nil
}
