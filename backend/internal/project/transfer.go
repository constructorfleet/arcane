package project

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/moby/moby/api/types/container"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/internal/project/children/listing"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type (
	deploymentHostChange struct {
		ProjectID     string `json:"projectId"`
		SourceID      string `json:"sourceId"`
		DestinationID string `json:"destinationId"`
	}
	projectTransfer struct {
		Colors    map[string]types.ProjectTagColor `json:"colors"`
		Encrypted map[string]bool                  `json:"encrypted"`
		Name      string                           `json:"name"`
		Entry     string                           `json:"entry"`
		Files     []projects.SyncFile              `json:"files"`
		Tags      []string                         `json:"tags"`
	}
	deploymentHostInput  struct{ Body deploymentHostChange }
	receiveTransferInput struct{ Body projectTransfer }
	sourceTransferInput  struct {
		Body      sourceTransferState
		ProjectID string `path:"projectId"`
	}
	sourceTransferState struct {
		ArchivedAt time.Time `json:"archivedAt"`
	}
)

const transferPath = "/project-deploy-host/transfer"

func registerDeployHostRoutes(api huma.API, h *ProjectHandler) {
	changeHost := handlerutil.Operation("change-project-deploy-host", http.MethodPost, "/project-deploy-host",
		"Change Project deploy host", "Move the saved bundle of a stopped Project", "Projects")
	changeHost.Security = handlerutil.DefaultOperationSecurity()
	// The handler checks the source and destination permissions separately.
	huma.Register(api, changeHost, h.changeDeployHost)

	for _, endpoint := range []struct {
		name, method, path string
	}{
		{"prepare-project-host-transfer", http.MethodPost, transferPath + "/{projectId}/prepare"},
		{"cancel-project-host-transfer", http.MethodPost, transferPath + "/{projectId}/cancel"},
		{"receive-project-host-transfer", http.MethodPost, transferPath},
	} {
		operation := middleware.RequireSudo(api, handlerutil.Operation(endpoint.name, endpoint.method,
			endpoint.path, "Transfer Project source", "Internal transfer between trusted HiveMind hosts", "Projects"))
		operation.Security = handlerutil.DefaultOperationSecurity()
		operation.MaxBodyBytes = 90 << 20
		switch endpoint.name {
		case "prepare-project-host-transfer":
			huma.Register(api, operation, h.prepareProjectHostTransfer)
		case "cancel-project-host-transfer":
			huma.Register(api, operation, h.cancelProjectHostTransfer)
		case "receive-project-host-transfer":
			huma.Register(api, operation, h.receiveProjectHostTransfer)
		}
	}
}

func (h *ProjectHandler) changeDeployHost(ctx context.Context, input *deploymentHostInput) (*handlerutil.Out[types.GitComposeSourceImportResponse], error) {
	change := input.Body
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermProjectsUpdate, change.SourceID) ||
		!permissions.Allows(authz.PermProjectsArchive, change.SourceID) ||
		!permissions.Allows(authz.PermProjectsCreate, change.DestinationID) ||
		!permissions.Allows(authz.PermProjectsDeploy, change.DestinationID) {
		return nil, huma.Error403Forbidden("You need permission to archive the source Project and create and deploy it on the destination host.")
	}
	result, err := h.projectService.changeDeployHost(ctx, change)
	if err != nil {
		return nil, err
	}
	return &handlerutil.Out[types.GitComposeSourceImportResponse]{Body: types.ApiResponse[types.GitComposeSourceImportResponse]{Success: true, Data: *result}}, nil
}

func (h *ProjectHandler) prepareProjectHostTransfer(ctx context.Context, input *sourceTransferInput) (*handlerutil.Out[projectTransfer], error) {
	bundle, err := h.projectService.prepareHostTransfer(ctx, input.ProjectID, input.Body.ArchivedAt)
	if err != nil {
		return nil, projectTransferAPIError(err)
	}
	return &handlerutil.Out[projectTransfer]{Body: types.ApiResponse[projectTransfer]{Success: true, Data: *bundle}}, nil
}

func (h *ProjectHandler) cancelProjectHostTransfer(ctx context.Context, input *sourceTransferInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.projectService.cancelHostTransfer(ctx, input.ProjectID, input.Body.ArchivedAt); err != nil {
		return nil, projectTransferAPIError(err)
	}
	return handlerutil.MessageOutput("Source Project restored", ""), nil
}

func (h *ProjectHandler) receiveProjectHostTransfer(ctx context.Context, input *receiveTransferInput) (*handlerutil.Out[types.GitComposeSourceImportResponse], error) {
	project, err := h.projectService.receiveHostTransfer(ctx, input.Body)
	if err != nil {
		return nil, projectTransferAPIError(err)
	}
	return &handlerutil.Out[types.GitComposeSourceImportResponse]{Body: types.ApiResponse[types.GitComposeSourceImportResponse]{Success: true, Data: *project}}, nil
}

func (s *ProjectService) changeDeployHost(ctx context.Context, change deploymentHostChange) (*types.GitComposeSourceImportResponse, error) {
	if change.SourceID == "" || change.DestinationID == "" || change.ProjectID == "" || change.SourceID == change.DestinationID {
		return nil, huma.Error400BadRequest("Select a different deploy host for a saved Project.")
	}
	if s.config.ControlPlane && (change.SourceID == "0" || change.DestinationID == "0") {
		return nil, huma.Error400BadRequest("Select a connected deploy host.")
	}
	path := "/api" + transferPath + "/" + url.PathEscape(change.ProjectID)
	state := sourceTransferState{ArchivedAt: time.Now().UTC().Truncate(time.Microsecond)}
	var bundle *projectTransfer
	if change.SourceID == "0" {
		local, err := s.prepareHostTransfer(ctx, change.ProjectID, state.ArchivedAt)
		if err != nil {
			return nil, projectTransferAPIError(err)
		}
		bundle = local
	} else {
		result, err := s.remoteProjects.JSON[types.ApiResponse[projectTransfer]](ctx, change.SourceID, http.MethodPost, path+"/prepare", state)
		if err != nil {
			return nil, s.restoreTransferSource(ctx, change, path, state, err)
		}
		bundle = &result.Data
	}
	var destination *types.GitComposeSourceImportResponse
	var err error
	if change.DestinationID == "0" {
		destination, err = s.receiveHostTransfer(ctx, *bundle)
		if err != nil {
			err = projectTransferAPIError(err)
		}
	} else {
		var result *types.ApiResponse[types.GitComposeSourceImportResponse]
		result, err = s.remoteProjects.JSON[types.ApiResponse[types.GitComposeSourceImportResponse]](ctx, change.DestinationID, http.MethodPost, "/api"+transferPath, bundle)
		if err == nil {
			destination = &result.Data
		}
	}
	if err == nil {
		return destination, nil
	}

	return nil, s.restoreTransferSource(ctx, change, path, state, err)
}

func (s *ProjectService) restoreTransferSource(ctx context.Context, change deploymentHostChange, path string, state sourceTransferState, cause error) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var restoreErr error
	if change.SourceID == "0" {
		restoreErr = s.cancelHostTransfer(cleanup, change.ProjectID, state.ArchivedAt)
	} else {
		_, restoreErr = s.remoteProjects.JSON[types.ApiResponse[types.MessageResponse]](cleanup, change.SourceID, http.MethodPost, path+"/cancel", state)
	}
	if restoreErr != nil {
		return huma.Error502BadGateway("Could not verify the transfer or restore the original Project. Check both hosts. The source files were retained.")
	}
	return cause
}

func (s *ProjectService) cancelHostTransfer(ctx context.Context, id string, archivedAt time.Time) error {
	unlock, err := s.LockProject(ctx, "cancel deploy host change", id)
	if err != nil {
		return err
	}
	defer unlock()
	project, err := s.GetProjectFromDatabaseByID(ctx, id)
	if errors.Is(err, common.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !project.IsArchived || project.ArchivedAt == nil || !project.ArchivedAt.Equal(archivedAt) {
		return nil
	}
	return s.unarchiveProject(ctx, project, types.SystemUser)
}

func (s *ProjectService) prepareHostTransfer(ctx context.Context, id string, archivedAt time.Time) (*projectTransfer, error) {
	unlock, err := s.LockProject(ctx, "change deploy host", id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	project, err := s.GetProjectFromDatabaseByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if project.IsArchived {
		return nil, common.Classify(common.ErrConflict, errors.New("unarchive the Project before changing its deploy host"))
	}
	snapshot := s.listing.Snapshot(ctx)
	if snapshot.Err != nil {
		return nil, fmt.Errorf("verify Project is stopped: %w", snapshot.Err)
	}
	for _, member := range snapshot.ProjectContainers(projectRecord(*project)) {
		switch member.State {
		case container.StateCreated, container.StateExited, container.StateDead:
		default:
			return nil, common.Classify(common.ErrProjectMustBeStopped, errors.New("stop the Project before changing its deploy host"))
		}
	}
	root, err := s.ProjectRootDirectory(ctx, project.Path)
	if err != nil {
		return nil, err
	}
	if !projects.IsSafeSubdirectory(root, project.Path) || filepath.Clean(root) == filepath.Clean(project.Path) {
		return nil, common.Classify(common.ErrConflict, errors.New("the Project needs its own saved source directory"))
	}
	parsed, err := s.loadComposeProjectForProject(ctx, project, nil)
	if err != nil {
		return nil, fmt.Errorf("load saved Compose before changing hosts: %w", err)
	}
	var binds []string
	for _, service := range parsed.Services {
		for _, mount := range service.Volumes {
			if mount.Type == "bind" && filepath.IsAbs(mount.Source) && projects.IsSafeSubdirectory(project.Path, mount.Source) {
				if relative, relativeErr := filepath.Rel(project.Path, mount.Source); relativeErr == nil {
					if relative == "." {
						return nil, common.Classify(common.ErrConflict, errors.New("the Project mounts its entire saved source directory"))
					}
					binds = append(binds, filepath.ToSlash(relative))
				}
			}
		}
	}
	files, err := readComposeDirectory(ctx, project.Path, binds)
	if err != nil {
		return nil, err
	}
	entry := projects.DefaultComposeFileName
	for _, candidate := range projects.ComposeFileCandidates {
		if slices.ContainsFunc(files, func(file projects.SyncFile) bool { return file.RelativePath == candidate }) {
			entry = candidate
			break
		}
	}
	encrypted := make(map[string]bool)
	for i := range files {
		file := &files[i]
		if libswarm.IsEncryptedSourceFile(file.Content, file.RelativePath) {
			decoded, decryptErr := libswarm.DecryptSourceFile(file.Content, file.RelativePath)
			if decryptErr != nil {
				return nil, common.Classify(common.ErrConflict, fmt.Errorf("unlock %s on the original host before transferring the Project", file.RelativePath))
			}
			file.Content = decoded
			encrypted[file.RelativePath] = true
		}
	}
	bundle := &projectTransfer{Name: project.Name, Entry: entry, Files: files, Encrypted: encrypted, Colors: map[string]types.ProjectTagColor{}}
	tags, err := s.GetProjectTags(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		if slices.Contains(tag.Sources, types.ProjectTagSourceUI) {
			bundle.Tags = append(bundle.Tags, tag.Name)
			bundle.Colors[tag.Name] = tag.Color
		}
	}
	if archiveErr := s.archiveStoppedProject(ctx, project, archivedAt, types.SystemUser); archiveErr != nil {
		return nil, archiveErr
	}
	return bundle, nil
}

func (s *ProjectService) receiveHostTransfer(ctx context.Context, bundle projectTransfer) (*types.GitComposeSourceImportResponse, error) {
	recipients := s.settingsService.GetStringSetting(ctx, "swarmSopsAgeRecipients")
	for i := range bundle.Files {
		file := &bundle.Files[i]
		if bundle.Encrypted[file.RelativePath] {
			encrypted, err := libswarm.EncryptSourceSecret(file.Content, file.RelativePath, recipients)
			if err != nil {
				return nil, common.Classify(common.ErrConflict, fmt.Errorf("could not protect %s on the destination host: %w", file.RelativePath, err))
			}
			file.Content = encrypted
		}
	}
	options, err := ComposeImportOptions(bundle.Name, bundle.Entry, bundle.Files, types.SystemUser)
	if err != nil {
		return nil, err
	}
	containers, err := s.dockerService.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("verify destination Project name: %w", err)
	}
	if members := listing.ObservedComposeContainers(containers, nil)[projects.NormalizeProjectName(bundle.Name)]; len(members) > 0 {
		return nil, common.Classify(common.ErrConflict, errors.New("a Project with this name already exists on the destination host"))
	}
	options.Tags, options.TagColors = bundle.Tags, bundle.Colors
	created, err := s.CreateProject(ctx, options)
	if err != nil {
		return nil, err
	}
	return &types.GitComposeSourceImportResponse{ID: created.ID, Name: created.Name}, nil
}

func isProjectBindPath(relative string, binds []string) bool {
	for _, bind := range binds {
		if relative == bind || strings.HasPrefix(relative, bind+"/") {
			return true
		}
	}
	return false
}

func projectTransferAPIError(err error) error {
	apiError := common.ToAPIError(err)
	return huma.NewError(apiError.HTTPStatus(), apiError.Message)
}
