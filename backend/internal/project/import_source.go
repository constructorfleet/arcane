package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"go.yaml.in/yaml/v4"

	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/project/children/listing"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

func ComposeImportOptions(name, entry string, files []projects.SyncFile, actor types.Actor) (CreateProjectOptions, error) {
	options := CreateProjectOptions{
		Name: name, Actor: actor, ExactName: true,
		Uploads:           make(map[int][]byte),
		ExecutableUploads: make(map[int]bool),
	}
	nested := entry != filepath.Base(entry)
	if nested {
		options.ComposeContent = fmt.Sprintf("name: %q\ninclude:\n  - path: %q\n", name, entry)
	}
	for _, file := range files {
		switch {
		case file.RelativePath == entry && !nested:
			options.ComposeContent = string(file.Content)
		case file.RelativePath == ".env":
			options.EnvContent = new(string(file.Content))
		case slices.Contains(projects.ComposeOverrideFileCandidates, file.RelativePath):
			if options.OverrideContent != nil {
				return options, common.Classify(common.ErrBadRequest, errors.New("repository has multiple Compose override files"))
			}
			options.OverrideContent = new(string(file.Content))
		default:
			index := len(options.Uploads)
			options.Uploads[index] = file.Content
			if file.Executable {
				options.ExecutableUploads[index] = true
			}
			options.Manifest.FileChanges = append(options.Manifest.FileChanges, types.WorkspaceFileChange{
				Operation: types.FileOpCreateFile, RelativePath: file.RelativePath, UploadIndex: new(index),
			})
		}
	}
	if strings.TrimSpace(options.ComposeContent) == "" {
		return options, common.Classify(common.ErrBadRequest, errors.New("source Compose file is empty"))
	}
	return options, nil
}

// ImportRepositorySource saves the repository source on the Docker host that owns it.
func (s *ProjectService) ImportRepositorySource(ctx context.Context, options CreateProjectOptions) (*types.GitComposeSourceImportResponse, error) {
	name := cmp.Or(projects.ComposeContentProjectName(options.ComposeContent), options.Name)
	var matchedObserved bool
	if !s.config.ControlPlane {
		containers, err := s.dockerService.ListContainers(ctx, true)
		if err != nil {
			return nil, fmt.Errorf("list Projects on deploy host: %w", err)
		}
		members := listing.ObservedComposeContainers(containers, nil)[projects.NormalizeProjectName(name)]
		if len(members) > 0 {
			workingDir := members[0].Labels[api.WorkingDirLabel]
			configFiles := members[0].Labels[api.ConfigFilesLabel]
			for _, member := range members {
				if workingDir == "" || configFiles == "" || member.Labels[api.WorkingDirLabel] != workingDir ||
					member.Labels[api.ConfigFilesLabel] != configFiles {
					return nil, common.Classify(common.ErrConflict, errors.New("multiple or unverifiable Compose sources use this Project name on the deploy host"))
				}
			}
			matchedObserved = true
		}
	}

	project, err := s.CreateProject(ctx, options)
	if err != nil {
		return nil, err
	}
	return &types.GitComposeSourceImportResponse{ID: project.ID, Name: project.Name, MatchedObserved: matchedObserved}, nil
}

// AdoptComposeContainer copies the project directory recorded by an existing
// container. Docker state and the source directory are unchanged.
func (s *ProjectService) AdoptComposeContainer(ctx context.Context, id string, actor types.Actor) (*types.GitComposeSourceImportResponse, error) {
	dockerClient, err := s.dockerService.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	result, err := dockerClient.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	details := result.Container
	if details.Config == nil {
		return nil, common.Classify(common.ErrBadRequest, errors.New("container configuration is unavailable"))
	}
	labels := details.Config.Labels
	name := labels["com.docker.compose.project"]
	service := labels["com.docker.compose.service"]
	directory := filepath.Clean(labels["com.docker.compose.project.working_dir"])
	if name == "" || service == "" || labels["com.docker.swarm.service.id"] != "" || labels[types.SwarmStackNamespaceLabel] != "" ||
		!filepath.IsAbs(directory) || directory == string(filepath.Separator) {
		return nil, common.Classify(common.ErrBadRequest, errors.New("container has no standalone Compose source directory"))
	}
	entry, override, err := observedComposeFilePaths(directory, labels["com.docker.compose.project.config_files"])
	if err != nil {
		return nil, err
	}
	files, err := readObservedComposeDirectory(ctx, directory)
	if err != nil {
		return nil, err
	}
	for i := range files {
		if override != "" && files[i].RelativePath == override {
			files[i].RelativePath = projects.DefaultComposeOverrideFileName
		}
	}
	options, err := ComposeImportOptions(name, entry, files, actor)
	if err != nil {
		return nil, err
	}
	options.ComposeContent, err = bindAdoptedComposeSource(options.ComposeContent, name, service, details.ID)
	if err != nil {
		return nil, err
	}
	project, err := s.CreateProject(ctx, options)
	if err != nil {
		return nil, err
	}
	return &types.GitComposeSourceImportResponse{ID: project.ID, Name: project.Name}, nil
}

func observedComposeFilePaths(directory, recordedPaths string) (string, string, error) {
	parts := strings.Split(recordedPaths, ",")
	invalid := common.Classify(common.ErrBadRequest, errors.New("adoption requires a Compose file and optional override in the recorded project directory"))
	if len(parts) > 2 {
		return "", "", invalid
	}
	for i, file := range parts {
		relative, err := filepath.Rel(directory, strings.TrimSpace(file))
		if err != nil || !filepath.IsLocal(relative) || relative == "." || filepath.Dir(relative) != "." {
			return "", "", invalid
		}
		parts[i] = relative
	}
	if len(parts) == 2 && parts[0] != parts[1] {
		return parts[0], parts[1], nil
	}
	return parts[0], "", nil
}

func (s *ProjectService) readObservedProjectCompose(ctx context.Context, directory string, members []container.Summary) (string, string, string) {
	if len(members) == 0 || !filepath.IsAbs(directory) || directory == string(filepath.Separator) {
		return "", "", ""
	}
	projectRoot, err := s.ProjectRootDirectory(ctx, directory)
	if err != nil || !projects.IsSafeSubdirectory(projectRoot, directory) || filepath.Clean(projectRoot) == filepath.Clean(directory) {
		return "", "", ""
	}
	recorded := members[0].Labels[api.ConfigFilesLabel]
	for _, member := range members {
		if member.Labels[api.WorkingDirLabel] != directory || member.Labels[api.ConfigFilesLabel] != recorded {
			return "", "", ""
		}
	}
	entry, override, err := observedComposeFilePaths(directory, recorded)
	if err != nil || !slices.Contains(projects.ComposeFileCandidates, entry) {
		return "", "", ""
	}
	root := acfs.Root{Path: directory}
	compose := readObservedComposeFile(ctx, root, entry)
	if compose == "" {
		return "", "", ""
	}
	if !slices.Contains(projects.ComposeOverrideFileCandidates, override) {
		override = ""
	}
	return entry, compose, readObservedComposeFile(ctx, root, override)
}

func readObservedComposeFile(ctx context.Context, root acfs.Root, name string) string {
	const limit = 1 << 20
	if name == "" {
		return ""
	}
	reader, _, err := root.OpenRead(ctx, "/"+name, limit+1)
	if err != nil {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if errors.Join(err, reader.Close()) != nil || len(data) > limit {
		return ""
	}
	return string(data)
}

func readObservedComposeDirectory(ctx context.Context, directory string) ([]projects.SyncFile, error) {
	return readComposeDirectory(ctx, directory, nil)
}

func readComposeDirectory(ctx context.Context, directory string, excludedBinds []string) ([]projects.SyncFile, error) {
	root := acfs.Root{Path: directory}
	files := make([]projects.SyncFile, 0)
	var size int64
	_, err := root.Walk(ctx, "/", acfstypes.WalkOptions{}, func(entry acfstypes.Entry) error {
		relative := strings.TrimPrefix(path.Clean(entry.Path), "/")
		if entry.IsDirectory || entry.IsSymlink || entry.Path == "/.git" || strings.HasPrefix(entry.Path, "/.git/") || isProjectBindPath(relative, excludedBinds) {
			return nil
		}
		if len(files) >= 500 || entry.Size > (64<<20)-size {
			return common.Classify(common.ErrBadRequest, errors.New("observed Compose directory exceeds import limits"))
		}
		mode := fs.FileMode(entry.UnixMode)
		if !mode.IsRegular() {
			return nil
		}
		reader, _, err := root.OpenRead(ctx, entry.Path, max(1, (64<<20)-size))
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("source directory changed during import: %w", err)
		}
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readFileErr := errors.Join(readErr, closeErr); readFileErr != nil {
			return readFileErr
		}
		size += int64(len(data))
		if size > 64<<20 {
			return common.Classify(common.ErrBadRequest, errors.New("observed Compose directory exceeds import limits"))
		}
		files = append(files, projects.SyncFile{
			RelativePath: relative, Content: data,
			Executable: mode.Perm()&0o111 != 0,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the recorded Compose directory on this host: %w", err)
	}
	return files, nil
}

func bindAdoptedComposeSource(source, project, service, containerID string) (string, error) {
	var model map[string]any
	if err := yaml.Unmarshal([]byte(source), &model); err != nil {
		return "", err
	}
	if model == nil {
		return "", common.Classify(common.ErrBadRequest, errors.New("observed Compose source is empty"))
	}
	model["name"] = project
	metadata, _ := model["x-hivemind"].(map[string]any)
	if metadata == nil {
		metadata = make(map[string]any)
		model["x-hivemind"] = metadata
	}
	metadata["adopted-containers"] = map[string]string{service: containerID}
	content, err := yaml.Marshal(model)
	return string(content), err
}

func writeExecutableProjectUploads(ctx context.Context, projectsDirectory, projectPath string, opts CreateProjectOptions, uploads map[int][]byte) error {
	if len(opts.ExecutableUploads) == 0 {
		return nil
	}
	var files []projects.SyncFile
	for _, change := range opts.Manifest.FileChanges {
		if change.UploadIndex != nil && opts.ExecutableUploads[*change.UploadIndex] && !protectedProjectSecretPath(change.RelativePath) {
			files = append(files, projects.SyncFile{
				RelativePath: change.RelativePath, Content: uploads[*change.UploadIndex], Executable: true,
			})
		}
	}
	_, err := projects.WriteSyncedDirectory(ctx, projectsDirectory, projectPath, files)
	return err
}
