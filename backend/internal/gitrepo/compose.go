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

func discoverComposeFiles(ctx context.Context, root string) ([]types.FileTreeNode, error) {
	var files []types.FileTreeNode
	var visited int
	err := filepath.WalkDir(root, func(name string, item fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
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
		if info.Size() > 2<<20 {
			return nil
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var compose struct {
			Services map[string]yaml.Node
			Include  yaml.Node
		}
		if yaml.Unmarshal(data, &compose) != nil || (len(compose.Services) == 0 && compose.Include.IsZero()) {
			return nil
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		files = append(files, types.FileTreeNode{
			Name: item.Name(), Path: filepath.ToSlash(relative), Type: types.FileTreeNodeTypeFile, Size: info.Size(),
		})
		return nil
	})
	return files, err
}
