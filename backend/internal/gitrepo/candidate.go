package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	composeLoader "github.com/compose-spec/compose-go/v2/loader"
	composeTypes "github.com/compose-spec/compose-go/v2/types"
	swarmLoader "github.com/docker/cli/cli/compose/loader"
	swarmSchema "github.com/docker/cli/cli/compose/schema"
	swarmTypes "github.com/docker/cli/cli/compose/types"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type candidateDocuments struct {
	ctx       context.Context
	root      *os.Root
	services  map[string]bool
	active    map[string]bool
	kind      string
	version   string
	count     int
	flatSwarm bool
}

const maxComposeCandidateSize = 2 << 20

func matchesImportLayout(entry, kind string) bool {
	if kind != "project" && kind != "stack" {
		return false
	}
	parts := strings.Split(path.Dir(entry), "/")
	switch parts[0] {
	case "stacks", "services", "projects":
		return parts[0] == kind+"s" && len(parts) > 1
	}
	if kind == "stack" {
		return parts[0] != "."
	}
	switch path.Base(entry) {
	case "stack.yml", "stack.yaml":
		return false
	case "compose.yml", "compose.yaml":
		return len(parts) < 2 || parts[len(parts)-1] != "compose"
	default:
		return true
	}
}

// The checkout is the maximum scope for a flat Swarm bundle. Project imports
// and SwarmCD bundles copy a subtree, so their references must stay in it.
func ValidateRepositorySource(ctx context.Context, checkout *os.Root, entry, kind string) error {
	if !matchesImportLayout(entry, kind) {
		return errors.New("the Compose entry path does not match the requested import type")
	}
	dir := path.Dir(entry)
	scope := "."
	canonicalBundle := strings.HasSuffix("/"+entry, "/"+types.SwarmCDComposePath)
	switch {
	case canonicalBundle:
		scope = path.Dir(dir)
	case kind == "project":
		scope = dir
	}

	root, err := checkout.OpenRoot(filepath.FromSlash(scope))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if scope != "." {
		entry = strings.TrimPrefix(entry, scope+"/")
		dir = path.Dir(entry)
	}
	env := make(projects.EnvMap)
	dotenv, err := readCandidateFile(root, path.Join(dir, ".env"))
	if err == nil {
		env, err = projects.ParseProjectEnvContent(string(dotenv), nil)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	docs := &candidateDocuments{
		ctx: ctx, root: root, kind: kind, services: map[string]bool{}, active: map[string]bool{},
		flatSwarm: !canonicalBundle && kind != "project",
	}
	if checkErr := docs.check(entry, dir, env); checkErr != nil {
		return checkErr
	}
	for _, basename := range []string{"compose.override.yaml", "compose.override.yml", "docker-compose.override.yml", "docker-compose.override.yaml"} {
		override := path.Join(dir, basename)
		if _, statErr := candidateFileInfo(root, override); errors.Is(statErr, fs.ErrNotExist) {
			continue
		}
		if checkErr := docs.check(override, dir, env); checkErr != nil {
			return checkErr
		}
		break
	}
	if len(docs.services) == 0 {
		return errors.New("unexpected number of services for the import type")
	}
	for name, hasSource := range docs.services {
		if !hasSource {
			return fmt.Errorf("service %q has no image, build, or inherited definition", name)
		}
	}
	return nil
}

func (docs *candidateDocuments) check(entry, dir string, env projects.EnvMap) error {
	if err := docs.ctx.Err(); err != nil {
		return err
	}
	if docs.active[entry] || docs.count >= 32 {
		return errors.New("too many or circular Compose file references")
	}
	docs.count++
	docs.active[entry] = true
	defer delete(docs.active, entry)
	data, err := readCandidateFile(docs.root, entry)
	if err != nil {
		return err
	}
	config, err := swarmLoader.ParseYAML(data)
	if err != nil {
		return err
	}
	if docs.kind == "project" {
		config, err = docs.composeModel(entry, config, env)
		if err != nil {
			return err
		}
	}
	for _, group := range []string{"configs", "secrets"} {
		for _, definition := range candidateMap(config[group]) {
			if file, present := candidateMap(definition)["file"]; present {
				if _, fileErr := docs.file(dir, file, false); fileErr != nil {
					return fileErr
				}
			}
		}
	}
	services := candidateMap(config["services"])
	for key, service := range services {
		definition := candidateMap(service)
		image, _ := definition["image"].(string)
		hasSource := strings.TrimSpace(image) != ""
		if docs.kind == "project" {
			hasSource = hasSource || definition["build"] != nil || definition["extends"] != nil
		}
		docs.services[key] = docs.services[key] || hasSource
		if envErr := docs.envFiles(dir, definition["env_file"]); envErr != nil {
			return envErr
		}
		if docs.kind == "stack" {
			// The Docker loader otherwise opens env_file paths on the host.
			delete(definition, "env_file")
		}
	}
	if docs.kind == "project" {
		return docs.checkProject(config, services, dir, env)
	}
	return docs.checkSwarm(config, env)
}

func (docs *candidateDocuments) composeModel(entry string, config map[string]any, env projects.EnvMap) (map[string]any, error) {
	return composeLoader.LoadModelWithContext(docs.ctx, composeTypes.ConfigDetails{
		ConfigFiles: []composeTypes.ConfigFile{{Filename: entry, Config: config}},
		Environment: env,
		WorkingDir:  docs.root.Name(),
	}, func(options *composeLoader.Options) {
		options.SetProjectName("repository-import", true)
		options.SkipInclude = true
		options.SkipExtends = true
		options.SkipNormalization = true
		options.ResolvePaths = false
	})
}

func (docs *candidateDocuments) checkProject(config, services map[string]any, dir string, env projects.EnvMap) error {
	for _, item := range candidateList(config["include"]) {
		values := candidateMap(item)
		if values == nil {
			values = map[string]any{"path": item}
		}
		if err := docs.checkInclude(dir, values, env); err != nil {
			return err
		}
	}
	for _, service := range services {
		if name, ok := candidateMap(candidateMap(service)["extends"])["file"]; ok {
			extended, err := docs.file(dir, name, false)
			if err != nil {
				return err
			}
			if checkErr := docs.check(extended, dir, env); checkErr != nil {
				return checkErr
			}
		}
	}
	return nil
}

func (docs *candidateDocuments) checkInclude(dir string, values map[string]any, parentEnv projects.EnvMap) error {
	names := candidateList(values["path"])
	entries := make([]string, 0, len(names))
	for _, name := range names {
		entry, err := docs.file(dir, name, false)
		if err != nil {
			return err
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return nil
	}

	// Compose loads an include's base and override files with one project directory.
	projectDir := path.Dir(entries[0])
	if specified, exists := values["project_directory"]; exists {
		resolved, err := candidatePath(dir, specified)
		if err != nil {
			return err
		}
		projectDir = resolved
	}
	env, err := docs.includeEnvironment(dir, projectDir, candidateList(values["env_file"]), parentEnv)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if checkErr := docs.check(entry, projectDir, env); checkErr != nil {
			return checkErr
		}
	}
	return nil
}

func (docs *candidateDocuments) includeEnvironment(dir, projectDir string, paths []any, parentEnv projects.EnvMap) (projects.EnvMap, error) {
	if len(paths) == 0 {
		filename := path.Join(projectDir, ".env")
		info, err := candidateFileInfo(docs.root, filename)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return parentEnv, nil
		case err != nil:
			return nil, err
		case info.IsDir():
			return parentEnv, nil
		}
		paths = []any{filename}
		dir = "."
	}

	local := make(projects.EnvMap)
	for _, value := range paths {
		if filename, ok := value.(string); ok && filename == "/dev/null" {
			continue
		}
		filename, err := docs.file(dir, value, false)
		if err != nil {
			return nil, err
		}
		content, err := readCandidateFile(docs.root, filename)
		if err != nil {
			return nil, err
		}
		lookup := maps.Clone(local)
		maps.Copy(lookup, parentEnv)
		parsed, err := projects.ParseProjectEnvContent(string(content), lookup)
		if err != nil {
			return nil, fmt.Errorf("read include environment %q: %w", filename, err)
		}
		maps.Copy(local, parsed)
	}
	maps.Copy(local, parentEnv)
	return local, nil
}

func (docs *candidateDocuments) checkSwarm(config map[string]any, env projects.EnvMap) error {
	version := swarmSchema.Version(config)
	if _, explicit := config["version"]; !explicit && docs.version != "" {
		version = docs.version
		config["version"] = version
	}
	if !strings.HasPrefix(version, "3.") || (docs.version != "" && docs.version != version) {
		return errors.New("expected matching Compose v3 files for the Swarm source")
	}
	docs.version = version
	// HiveMind assigns the Swarm name from the destination.
	delete(config, "name")
	_, err := swarmLoader.Load(swarmTypes.ConfigDetails{
		Version: version, WorkingDir: docs.root.Name(),
		ConfigFiles: []swarmTypes.ConfigFile{{Config: config}}, Environment: env,
	})
	if err != nil {
		return err
	}
	if unsupported := swarmLoader.GetUnsupportedProperties(config); len(unsupported) > 0 {
		return fmt.Errorf("unsupported Swarm options: %s", strings.Join(unsupported, ", "))
	}
	return nil
}

func (docs *candidateDocuments) envFiles(dir string, value any) error {
	for _, item := range candidateList(value) {
		options := candidateMap(item)
		if options == nil {
			options = map[string]any{"path": item}
		}
		if docs.kind != "project" && candidateMap(item) != nil {
			_, hasRequired := options["required"].(bool)
			supportedKeys := len(options) == 1 || (len(options) == 2 && hasRequired)
			if !docs.flatSwarm || !supportedKeys {
				return errors.New("unsupported Swarm env_file options")
			}
		}
		if _, err := docs.file(dir, options["path"], options["required"] == false); err != nil {
			return err
		}
	}
	return nil
}

func (docs *candidateDocuments) file(dir string, value any, optional bool) (string, error) {
	name, err := candidatePath(dir, value)
	if err != nil {
		return "", err
	}
	info, err := candidateFileInfo(docs.root, name)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return name, nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%q must be a regular file", name)
	}
	return name, nil
}

func candidateFileInfo(root *os.Root, name string) (fs.FileInfo, error) {
	var info fs.FileInfo
	var err error
	var relative string
	for part := range strings.SplitSeq(name, "/") {
		relative = path.Join(relative, part)
		info, err = root.Lstat(relative)
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%q contains a symlink", name)
		}
	}
	return info, nil
}

func readCandidateFile(root *os.Root, name string) ([]byte, error) {
	info, err := candidateFileInfo(root, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxComposeCandidateSize {
		return nil, fmt.Errorf("%q is not a supported Compose source file", name)
	}
	return root.ReadFile(name)
}

func candidatePath(dir string, value any) (string, error) {
	file, ok := value.(string)
	if !ok || file == "" || path.IsAbs(file) || strings.ContainsAny(file, "\\$") {
		return "", errors.New("backing files must use literal repository-relative paths")
	}
	name := path.Join(dir, file)
	if !filepath.IsLocal(name) || slices.Contains(strings.Split(name, "/"), ".git") {
		return "", errors.New("backing file escapes the source directory")
	}
	return name, nil
}

func candidateMap(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func candidateList(value any) []any {
	switch items := value.(type) {
	case nil:
		return nil
	case []any:
		return items
	default:
		return []any{items}
	}
}
