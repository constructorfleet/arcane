package deployment

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	composetypes "github.com/compose-spec/compose-go/v2/types"

	"kit.getarcane.app"
	"kit.getarcane.app/acfs"

	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
)

// PrepareProjectDeployment resolves protected inputs only on the ephemeral Compose model.
// Compose injects inline content into the container without creating a plaintext source file.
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
			// Compose skips the bind mount for environment-backed secrets. Its
			// injector uses Content first, so no variable contains the plaintext.
			value.Environment = "HIVEMIND_PROTECTED_FILE"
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
		if service.ReadOnly {
			return fmt.Errorf("service %q cannot receive protected files in a read-only container", key)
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
	path, err := root.LogicalPath(source.File)
	if errors.Is(err, acfs.ErrOutsideRoot) {
		return source, "", nil
	}
	if err != nil {
		return source, "", err
	}
	encrypted, err := root.ReadFile(ctx, path)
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
	if len(plaintext) == 0 {
		return source, "", errors.New("cannot inject an empty protected file into Docker Compose")
	}
	source.File = ""
	source.Content = string(plaintext)
	return source, kit.SHA256Hex(encrypted), nil
}
