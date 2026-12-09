package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/compose-spec/compose-go/v2/template"
	"go.yaml.in/yaml/v4"

	"kit.getarcane.app/acfs"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

func protectedProjectSecretPath(relative string) bool {
	return filepath.IsLocal(relative) && strings.HasPrefix(filepath.ToSlash(filepath.Clean(relative)), "secrets/")
}

func (s *ProjectService) protectProjectUploads(
	ctx context.Context,
	root acfs.Root,
	changes []types.WorkspaceFileChange,
	uploads map[int][]byte,
	protectedPaths map[string]bool,
) (map[int][]byte, error) {
	recipients := s.settingsService.GetStringSetting(ctx, "swarmSopsAgeRecipients")
	result := maps.Clone(uploads)
	if protectedPaths == nil {
		protectedPaths = make(map[string]bool)
	}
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
		relative := filepath.ToSlash(filepath.Clean(change.RelativePath))
		protect := protectedPaths[relative] || protectedProjectSecretPath(relative)
		if !protect && change.Operation == types.FileOpUpdateFile {
			existing, err := root.ReadFile(ctx, "/"+relative)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("inspect existing input protection: %w", err)
			}
			protect = libswarm.IsEncryptedSourceFile(existing, relative)
		}
		if protect {
			encrypted, err := libswarm.EncryptSourceSecret(value, relative, recipients)
			if err != nil {
				return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("could not protect %s: %w", relative, err))
			}
			result[id] = encrypted
		}
	}
	return result, nil
}

func projectWorkspaceProtectedView(file *types.WorkspaceFileContent, reveal, declaredSecret bool) error {
	encrypted := file.Content != "" && libswarm.IsEncryptedSourceFile([]byte(file.Content), file.RelativePath)
	file.Protected = encrypted || protectedProjectSecretPath(file.RelativePath) || declaredSecret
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

// collectDeclaredProjectFiles records only local file references, never values.
func collectDeclaredProjectFiles(paths map[string]bool, composePath string, data []byte, lookup template.Mapping, secretsOnly bool) ([]string, error) {
	type source struct {
		File string `yaml:"file"`
	}
	var doc struct {
		Configs map[string]source `yaml:"configs"`
		Secrets map[string]source `yaml:"secrets"`
		Include []yaml.Node       `yaml:"include"`
	}
	if len(data) == 0 || yaml.Unmarshal(data, &doc) != nil {
		return nil, nil
	}
	sections := []map[string]source{doc.Secrets}
	if !secretsOnly {
		sections = append(sections, doc.Configs)
	}
	for _, entries := range sections {
		for _, entry := range entries {
			filename, err := resolveProtectedProjectPath(entry.File, lookup)
			if err != nil {
				return nil, err
			}
			if filename == "" || filepath.IsAbs(filename) {
				continue
			}
			relative := path.Join(path.Dir(composePath), filename)
			if filepath.IsLocal(relative) && relative != "." {
				paths[relative] = true
			}
		}
	}

	return includedProjectPaths(composePath, doc.Include, lookup)
}

func includedProjectPaths(composePath string, sources []yaml.Node, lookup template.Mapping) ([]string, error) {
	var includes []string
	for _, include := range sources {
		paths := &include
		if include.Kind == yaml.MappingNode {
			paths = nil
			for i := 0; i+1 < len(include.Content); i += 2 {
				if include.Content[i].Value == "path" {
					paths = include.Content[i+1]
					break
				}
			}
		}
		if paths == nil {
			continue
		}
		entries := paths.Content
		if paths.Kind == yaml.ScalarNode {
			entries = []*yaml.Node{paths}
		}
		for _, entry := range entries {
			if entry.Kind != yaml.ScalarNode {
				continue
			}
			filename, err := resolveProtectedProjectPath(entry.Value, lookup)
			if err != nil {
				return nil, err
			}
			if filename == "" || filepath.IsAbs(filename) {
				continue
			}
			relative := path.Join(path.Dir(composePath), filename)
			if filepath.IsLocal(relative) && relative != "." {
				includes = append(includes, relative)
			}
		}
	}
	return includes, nil
}

func resolveProtectedProjectPath(file string, lookup template.Mapping) (string, error) {
	if !strings.Contains(file, "$") {
		return file, nil
	}
	resolved, err := template.Substitute(file, lookup)
	if err != nil || resolved == "" || strings.Contains(resolved, "$") {
		return "", common.Classify(common.ErrProjectWorkspaceBadRequest, errors.New("cannot resolve a protected project file path before saving"))
	}
	return resolved, nil
}

func uploadedProjectFiles(changes []types.WorkspaceFileChange, uploads map[int][]byte) map[string][]byte {
	files := make(map[string][]byte)
	for _, change := range changes {
		if change.UploadIndex != nil && filepath.IsLocal(change.RelativePath) {
			files[filepath.ToSlash(filepath.Clean(change.RelativePath))] = uploads[*change.UploadIndex]
		}
	}
	return files
}

func projectUploadProtectionForSave(
	ctx context.Context, projectRoot, projectPath string, files map[string][]byte,
	entryPoints []string, envContent *string,
) (map[string]bool, error) {
	if data, exists := files[projects.EffectiveEnvFileName]; envContent == nil && exists {
		envContent = new(string(data))
	}
	environment, err := projects.BuildValidationEnvironment(ctx, projectRoot, projectPath, envContent)
	if err != nil {
		return nil, err
	}
	return projectUploadProtection(files, entryPoints, environment)
}

func projectUploadProtection(files map[string][]byte, entryPoints []string, environment projects.EnvMap) (map[string]bool, error) {
	return projectFileProtection(files, entryPoints, environment, false)
}

func projectFileProtection(files map[string][]byte, entryPoints []string, environment projects.EnvMap, secretsOnly bool) (map[string]bool, error) {
	protected := make(map[string]bool)
	seen := make(map[string]bool)
	for len(entryPoints) != 0 {
		entry := entryPoints[0]
		entryPoints = entryPoints[1:]
		if seen[entry] {
			continue
		}
		seen[entry] = true
		lookup := func(key string) (string, bool) {
			value, ok := environment[key]
			return value, ok
		}
		includes, err := collectDeclaredProjectFiles(protected, entry, files[entry], lookup, secretsOnly)
		if err != nil {
			return nil, err
		}
		entryPoints = append(entryPoints, includes...)
	}
	return protected, nil
}
