package gitrepo

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"getarcane.dev/types/v3"
)

func discoverComposeFiles(ctx context.Context, root, kind string) ([]types.FileTreeNode, error) {
	checkout, openErr := os.OpenRoot(root)
	if openErr != nil {
		return nil, openErr
	}
	defer func() { _ = checkout.Close() }()

	var files []types.FileTreeNode
	var visited int
	walkErr := filepath.WalkDir(root, func(name string, item fs.DirEntry, entryErr error) error {
		if entryErr != nil {
			return entryErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		visited++
		if visited > 50000 || len(files) >= 1000 {
			return errors.New("repository exceeds Compose discovery limits; import a specific Compose path")
		}
		if item.IsDir() && name != root && strings.HasPrefix(item.Name(), ".") {
			return filepath.SkipDir
		}
		knownNames := []string{"compose.yml", "compose.yaml", "docker-compose.yml", "docker-compose.yaml", "stack.yml", "stack.yaml"}
		if !item.Type().IsRegular() || !slices.Contains(knownNames, item.Name()) {
			return nil
		}
		info, err := item.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxComposeCandidateSize {
			return nil
		}
		relative, pathErr := filepath.Rel(root, name)
		if pathErr != nil {
			return pathErr
		}
		entry := filepath.ToSlash(relative)
		var serviceCount *int
		if kind == "" {
			data, readErr := checkout.ReadFile(relative)
			if readErr != nil {
				return readErr
			}
			var compose struct {
				Services map[string]yaml.Node
				Include  yaml.Node
			}
			if yaml.Unmarshal(data, &compose) != nil || (len(compose.Services) == 0 && compose.Include.IsZero()) {
				return nil
			}
			if compose.Include.IsZero() {
				serviceCount = new(len(compose.Services))
			}
		} else if ValidateRepositorySource(ctx, checkout, entry, kind) != nil {
			return ctx.Err()
		}
		files = append(files, types.FileTreeNode{
			Name: item.Name(), Path: entry, Type: types.FileTreeNodeTypeFile, Size: info.Size(),
			ComposeServiceCount: serviceCount,
		})
		return nil
	})
	return files, walkErr
}
