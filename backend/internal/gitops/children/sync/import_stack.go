package sync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/types/v3"
)

type flatStackImport struct {
	copied   map[string]bool
	root     acfs.Root
	dir      string
	source   types.SwarmStackSource
	maxFiles int
	maxBytes int64
}

func readFlatStackBundle(ctx context.Context, root acfs.Root, entry string, maxFiles int, maxBytes int64) (types.SwarmStackSource, error) {
	imp := &flatStackImport{
		root: root, dir: path.Dir(entry), copied: make(map[string]bool),
		source: types.SwarmStackSource{ComposePath: types.SwarmCDComposePath}, maxFiles: maxFiles, maxBytes: maxBytes,
	}
	content, err := imp.read(ctx, entry)
	if err != nil {
		return imp.source, err
	}
	if imp.source.ComposeContent, err = imp.rewrite(ctx, content); err != nil {
		return imp.source, err
	}
	for _, name := range []string{"compose.override.yaml", "compose.override.yml", "docker-compose.override.yml", "docker-compose.override.yaml"} {
		override, readErr := imp.read(ctx, path.Join(imp.dir, name))
		if errors.Is(readErr, fs.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return imp.source, readErr
		}
		if imp.source.OverrideContent, err = imp.rewrite(ctx, override); err != nil {
			return imp.source, err
		}
		break
	}
	env, err := imp.read(ctx, path.Join(imp.dir, ".env"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return imp.source, err
	}
	imp.source.EnvContent = string(env)
	return imp.source, nil
}

func (imp *flatStackImport) read(ctx context.Context, name string) ([]byte, error) {
	if name == ".git" || strings.HasPrefix(name, ".git/") || strings.Contains(name, "/.git/") {
		return nil, errors.New("cannot read repository metadata as a stack source")
	}
	stat, err := imp.root.Stat(ctx, "/"+name, acfstypes.StatOptions{FollowFinal: true})
	if err != nil {
		return nil, err
	}
	if stat.IsDirectory {
		return nil, fmt.Errorf("expected a regular backing file at %q", name)
	}
	if imp.maxFiles <= 0 || imp.maxBytes <= 0 || stat.Size > imp.maxBytes {
		return nil, errors.New("stack import exceeds the repository file or size limit")
	}
	data, err := imp.root.ReadFile(ctx, "/"+name)
	if err != nil {
		return nil, err
	}
	imp.maxFiles--
	imp.maxBytes -= int64(len(data))
	return data, nil
}

func (imp *flatStackImport) relocate(ctx context.Context, field *yaml.Node, folder string, allowMissing bool) error {
	if field.Kind != yaml.ScalarNode || field.Value == "" || strings.ContainsAny(field.Value, "\\$") || path.IsAbs(field.Value) {
		return errors.New("backing files must use literal paths relative to the Compose file")
	}
	resolved := path.Join(imp.dir, field.Value)
	if !filepath.IsLocal(resolved) || resolved == "." {
		return fmt.Errorf("backing file %q is outside the repository source", field.Value)
	}
	destination := path.Join(folder, resolved)
	if !imp.copied[destination] {
		data, err := imp.read(ctx, resolved)
		switch {
		case err == nil:
			imp.source.Files = append(imp.source.Files, types.SwarmSyncFile{RelativePath: destination, Content: data})
		case !allowMissing || !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("read backing file %q: %w", resolved, err)
		}
		imp.copied[destination] = true
	}
	field.Value = "../" + destination
	return nil
}

func (imp *flatStackImport) rewrite(ctx context.Context, data []byte) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return "", errors.New("expected a Compose mapping")
	}
	root := doc.Content[0]
	// Compose project names are supplied by the stack's destination name.
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == "name" {
			root.Content = append(root.Content[:i], root.Content[i+2:]...)
			break
		}
	}
	for _, section := range []struct{ key, folder string }{{"configs", "files"}, {"secrets", "secrets"}} {
		group := stackImportField(root, section.key)
		if group == nil {
			continue
		}
		for i := 1; i < len(group.Content); i += 2 {
			if file := stackImportField(group.Content[i], "file"); file != nil {
				if err := imp.relocate(ctx, file, section.folder, true); err != nil {
					return "", err
				}
			}
		}
	}
	if services := stackImportField(root, "services"); services != nil {
		for i := 1; i < len(services.Content); i += 2 {
			if env := stackImportField(services.Content[i], "env_file"); env != nil {
				if err := imp.rewriteEnvFiles(ctx, env); err != nil {
					return "", err
				}
			}
		}
	}
	out, err := yaml.Marshal(&doc)
	return string(out), err
}

func (imp *flatStackImport) rewriteEnvFiles(ctx context.Context, env *yaml.Node) error {
	items := []*yaml.Node{env}
	if env.Kind == yaml.SequenceNode {
		items = env.Content
	}
	retained := make([]*yaml.Node, 0, len(items))
	for _, item := range items {
		file := item
		var required *yaml.Node
		if item.Kind == yaml.MappingNode {
			file = stackImportField(item, "path")
			required = stackImportField(item, "required")
		}
		if file == nil {
			return errors.New("env_file needs a path")
		}
		optional := required != nil && required.Tag == "!!bool" && required.Value == "false"
		if err := imp.relocate(ctx, file, "files", false); err != nil {
			if optional && errors.Is(err, fs.ErrNotExist) {
				// No backing file exists. Omitting the absent entry keeps
				// the bundle readable by the native Docker stack CLI.
				continue
			}
			return err
		}
		if item.Kind == yaml.MappingNode && (len(item.Content) == 2 || (len(item.Content) == 4 && required != nil && !optional)) {
			item = file
		}
		retained = append(retained, item)
	}
	switch {
	case env.Kind == yaml.SequenceNode:
		env.Content = retained
	case len(retained) == 0:
		*env = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	case retained[0] != env:
		*env = *retained[0]
	}
	return nil
}

func stackImportField(node *yaml.Node, key string) *yaml.Node {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}
