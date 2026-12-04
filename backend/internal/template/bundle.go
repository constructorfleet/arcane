package template

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type templateCompose struct {
	Services map[string]any `yaml:"services"`
	Secrets  map[string]struct {
		File string `yaml:"file"`
	} `yaml:"secrets"`
}

func validateTemplateBundle(kind, content string, bundle *types.TemplateBundle) error {
	if kind != "compose" && kind != "stack" && kind != "service" {
		return common.Classify(common.ErrValidation, errors.New("unsupported template type"))
	}
	if kind == "service" {
		var source templateCompose
		if err := yaml.Unmarshal([]byte(content), &source); err != nil || len(source.Services) != 1 {
			return common.Classify(common.ErrValidation, errors.New("a Swarm service template must define exactly one service"))
		}
	}
	if bundle == nil {
		return nil
	}
	if bundle.ComposePath != "" && !validTemplatePath(bundle.ComposePath) {
		return common.Classify(common.ErrValidation, errors.New("invalid template Compose path"))
	}
	protected, err := templateSecretPaths(path.Dir(bundle.ComposePath), content, bundle.OverrideContent)
	if err != nil {
		return common.Classify(common.ErrValidation, errors.New("template contains invalid Compose YAML"))
	}
	paths := make(map[string]bool, len(bundle.Files))
	for _, file := range bundle.Files {
		relativePath := file.RelativePath
		if !validTemplatePath(relativePath) || relativePath == bundle.ComposePath || paths[relativePath] {
			return common.Classify(common.ErrValidation, fmt.Errorf("invalid or duplicate template file path %q", relativePath))
		}
		paths[relativePath] = true
		if (protected[relativePath] || strings.Contains("/"+strings.ToLower(relativePath), "/secrets/")) && !swarm.IsEncryptedSourceFile(file.Content, relativePath) {
			return common.Classify(common.ErrValidation, fmt.Errorf("template secret %q must be SOPS encrypted", relativePath))
		}
	}
	return nil
}

func validTemplatePath(relativePath string) bool {
	return relativePath != "." && fs.ValidPath(relativePath) && !strings.ContainsAny(relativePath, "\\:\x00")
}

func templateSecretPaths(directory string, contents ...string) (map[string]bool, error) {
	paths := make(map[string]bool)
	for _, content := range contents {
		var compose templateCompose
		if err := yaml.Unmarshal([]byte(content), &compose); err != nil {
			return nil, err
		}
		for _, secret := range compose.Secrets {
			if secret.File != "" && !path.IsAbs(secret.File) {
				paths[path.Join(directory, secret.File)] = true
			}
		}
	}
	return paths, nil
}
