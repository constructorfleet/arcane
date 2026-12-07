package project

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	compose "github.com/compose-spec/compose-go/v2/types"

	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/types/v3"
)

func projectFileResources(ctx context.Context, projectPath string, model *compose.Project) *types.ProjectFileResources {
	root := acfs.Root{Path: projectPath}
	result := &types.ProjectFileResources{Configs: []types.ProjectFileResource{}, Secrets: []types.ProjectFileResource{}}
	configUses := map[string][]types.ProjectFileUse{}
	secretUses := map[string][]types.ProjectFileUse{}
	for _, name := range slices.Sorted(maps.Keys(model.Services)) {
		service := model.Services[name]
		for _, ref := range service.Configs {
			target := ref.Target
			if target == "" {
				target = "/" + ref.Source
			}
			configUses[ref.Source] = append(configUses[ref.Source], types.ProjectFileUse{Service: name, Target: target})
		}
		for _, ref := range service.Secrets {
			target := ref.Target
			if !strings.HasPrefix(target, "/") {
				if target == "" {
					target = ref.Source
				}
				target = "/run/secrets/" + target
			}
			secretUses[ref.Source] = append(secretUses[ref.Source], types.ProjectFileUse{Service: name, Target: target})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(model.Configs)) {
		result.Configs = append(result.Configs, describeProjectFile(ctx, root, name, compose.FileObjectConfig(model.Configs[name]), configUses[name]))
	}
	for _, name := range slices.Sorted(maps.Keys(model.Secrets)) {
		result.Secrets = append(result.Secrets, describeProjectFile(ctx, root, name, compose.FileObjectConfig(model.Secrets[name]), secretUses[name]))
	}
	return result
}

func describeProjectFile(ctx context.Context, root acfs.Root, name string, source compose.FileObjectConfig, uses []types.ProjectFileUse) types.ProjectFileResource {
	if uses == nil {
		uses = []types.ProjectFileUse{}
	}
	result := types.ProjectFileResource{Name: name, Uses: uses, Status: "inline"}
	switch {
	case bool(source.External):
		result.Status = "external"
	case source.Environment != "":
		result.Status = "environment"
	case source.File != "":
		result.Status = "missing"
		file := source.File
		if !filepath.IsAbs(file) {
			file = filepath.Join(root.Path, file)
		}
		logical, err := root.LogicalPath(file)
		if err == nil && logical != "/" {
			result.Path = strings.TrimPrefix(logical, "/")
			if entry, statErr := root.Stat(ctx, logical, acfstypes.StatOptions{}); statErr == nil && !entry.IsDirectory && !entry.IsSymlink {
				result.Status = "available"
			}
		}
	}
	return result
}
