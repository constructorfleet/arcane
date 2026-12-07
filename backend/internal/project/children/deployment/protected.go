package deployment

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	composetypes "github.com/compose-spec/compose-go/v2/types"

	"kit.getarcane.app"
	"kit.getarcane.app/acfs"

	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
)

// PrepareProjectDeployment materializes protected backing files for host bind mounts.
// The durable Compose source continues to reference the encrypted files.
func PrepareProjectDeployment(projectPath string) projects.PrepareProjectFunc {
	return func(ctx context.Context, project *composetypes.Project) error {
		if err := resolveProtectedProjectFiles(ctx, acfs.Root{Path: projectPath}, project); err != nil {
			return err
		}
		return PrepareProjectBindDirectories(projectPath)(ctx, project)
	}
}

func resolveProtectedProjectFiles(ctx context.Context, root acfs.Root, project *composetypes.Project) error {
	secretRevisions := make(map[string]string)
	for key, source := range project.Secrets {
		value, revision, err := resolveProtectedProjectFile(ctx, root, composetypes.FileObjectConfig(source))
		if err != nil {
			return fmt.Errorf("secret %q: %w", key, err)
		}
		if revision != "" {
			project.Secrets[key] = composetypes.SecretConfig(value)
			secretRevisions[key] = revision
		}
	}
	configRevisions := make(map[string]string)
	for key, source := range project.Configs {
		value, revision, err := resolveProtectedProjectFile(ctx, root, composetypes.FileObjectConfig(source))
		if err != nil {
			return fmt.Errorf("config %q: %w", key, err)
		}
		if revision != "" {
			project.Configs[key] = composetypes.ConfigObjConfig(value)
			configRevisions[key] = revision
		}
	}
	for key, service := range project.Services {
		var revisions []string
		for _, ref := range service.Secrets {
			if rev := secretRevisions[ref.Source]; rev != "" {
				revisions = append(revisions, "secret:"+ref.Source+":"+rev)
			}
		}
		for _, ref := range service.Configs {
			if rev := configRevisions[ref.Source]; rev != "" {
				revisions = append(revisions, "config:"+ref.Source+":"+rev)
			}
		}
		if len(revisions) == 0 {
			continue
		}
		// Compose hashes service configuration to decide which containers to recreate.
		// Use ciphertext revisions so this label cannot be used to guess the plaintext.
		slices.Sort(revisions)
		service.Labels = maps.Clone(service.Labels)
		if service.Labels == nil {
			service.Labels = make(composetypes.Labels)
		}
		service.Labels["app.getarcane.compose.protected-revision"] = kit.SHA256Hex(strings.Join(revisions, "\n"))
		project.Services[key] = service
	}
	return nil
}

func resolveProtectedProjectFile(ctx context.Context, root acfs.Root, source composetypes.FileObjectConfig) (composetypes.FileObjectConfig, string, error) {
	if source.File == "" || source.External {
		return source, "", nil
	}
	logical, err := root.LogicalPath(source.File)
	if errors.Is(err, acfs.ErrOutsideRoot) {
		return source, "", nil
	}
	if err != nil {
		return source, "", err
	}
	encrypted, err := root.ReadFile(ctx, logical)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, acfs.ErrOutsideRoot) {
		return source, "", nil
	}
	if err != nil {
		return source, "", err
	}

	plaintext, err := libswarm.DecryptSourceFile(encrypted, source.File)
	if err != nil {
		return source, "", err
	}
	if !libswarm.IsEncryptedSourceFile(encrypted, source.File) {
		return source, "", nil
	}

	revision := kit.SHA256Hex(encrypted)
	// A new ciphertext revision gets a new pathname. Existing containers can
	// restart with the source inode for their current revision until replaced.
	staged := path.Join("/", projects.ProjectRuntimeDirectory, revision, path.Base(logical))
	if mkdirErr := root.MkdirAll(ctx, path.Dir(staged), 0o700); mkdirErr != nil {
		return source, "", mkdirErr
	}
	if writeErr := root.Write(ctx, staged, plaintext, acfs.WriteOptions{Mode: 0o444, Exclusive: true}); writeErr != nil &&
		!errors.Is(writeErr, acfs.ErrAlreadyExists) {
		return source, "", writeErr
	}
	source.File = filepath.Join(root.Path, filepath.FromSlash(strings.TrimPrefix(staged, "/")))
	return source, revision, nil
}
