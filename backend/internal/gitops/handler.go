package gitops

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/containerd/errdefs"
	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/gitops/children/backup"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/agent"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/types/v3"
)

type (
	GitOpsSyncHandler struct {
		syncService *GitOpsSyncService
	}

	ListGitOpsSyncsInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Search        string `query:"search" doc:"Search query"`
		Sort          string `query:"sort" doc:"Column to sort by"`
		Order         string `query:"order" default:"asc" doc:"Sort direction"`
		Mode          string `query:"mode" doc:"Filter by direction (deploy, backup, or bidirectional)"`
		ProjectID     string `query:"projectId" doc:"Filter by linked project ID"`
		RepositoryID  string `query:"repositoryId" doc:"Filter by repository ID"`
		AutoSync      string `query:"autoSync" doc:"Filter by automatic sync (true or false)"`
		Start         int    `query:"start" default:"0" doc:"Start index"`
		Limit         int    `query:"limit" default:"20" doc:"Items per page"`
	}

	ListGitOpsSyncsOutput struct {
		Body types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]
	}

	CreateGitOpsSyncInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		types.Create[types.GitOpsSync]
	}

	GetGitOpsSyncInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
	}

	UpdateGitOpsSyncInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
		types.Update[types.GitOpsSync]
	}

	DeleteGitOpsSyncInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
	}

	GitOpsSyncActionInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
		Action        string `query:"action" required:"true" enum:"sync" doc:"Sync action"`
	}

	GetSyncStatusInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
	}

	BrowseSyncFilesInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
		Path          string `query:"path" doc:"Path to browse (optional)"`
		Revision      string `query:"revision" doc:"Full commit hash of a backup revision (optional)"`
	}

	ImportGitComposeSourceInput struct {
		EnvironmentID string `path:"id"`
		Body          types.GitComposeSourceImportRequest
	}

	ImportGitStackSourceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.GitStackSourceImportRequest
	}

	BackupPreviewInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
	}

	BackupHistoryInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
		Limit         int    `query:"limit" default:"20" doc:"Maximum number of revisions"`
	}

	BackupRevisionInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
		Commit        string `path:"commit" doc:"Commit hash"`
	}

	RestoreBackupCopyInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Backup ID"`
		Body          types.GitOpsBackupRestoreRequest
	}

	ResolveBackupConflictInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SyncID        string `path:"syncId" doc:"Sync ID"`
		Body          types.GitOpsResolveBackupConflictRequest
	}
)

const (
	maxBackupHistoryLimit = 200
)

func requireConditionPermissions(ctx context.Context, environmentID string, conditions authz.PermissionConditions, field, value string) error {
	ps, _ := middleware.PermissionsFromContext(ctx)
	for _, perm := range conditions.Required(field, value) {
		if !ps.Allows(perm, environmentID) {
			return huma.Error403Forbidden("permission denied: " + perm)
		}
	}
	return nil
}

func (h *GitOpsSyncHandler) requireBackupSyncPermission(ctx context.Context, environmentID, syncID string, conditions authz.PermissionConditions) error {
	sync, err := h.syncService.GetSyncByID(ctx, environmentID, syncID)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return huma.NewError(apiErr.HTTPStatus(), "Failed to retrieve GitOps sync")
	}
	return requireConditionPermissions(ctx, environmentID, conditions, "mode", sync.Mode)
}

func (h *GitOpsSyncHandler) ListSyncs(ctx context.Context, input *ListGitOpsSyncsInput) (*ListGitOpsSyncsOutput, error) {
	params := handlerutil.PaginationParams(input.Start, input.Limit, input.Sort, input.Order, input.Search)
	for key, value := range map[string]string{"mode": input.Mode, "projectId": input.ProjectID, "repositoryId": input.RepositoryID, "autoSync": input.AutoSync} {
		params.Filters[key] = cmp.Or(value, params.Filters[key])
	}

	if _, ok := httpx.EnvironmentScopeFromContext(ctx); ok {
		body, err := h.syncService.AggregateSyncs(ctx, params)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to list GitOps syncs: " + err.Error())
		}
		return &ListGitOpsSyncsOutput{Body: body}, nil
	}

	if h.syncService.controlPlane {
		body, err := h.syncService.listControlPlaneBackups(ctx, input.EnvironmentID, params)
		if err != nil {
			return nil, huma.Error502BadGateway("Failed to load Resource backups")
		}
		return &ListGitOpsSyncsOutput{Body: body}, nil
	}

	syncs, paginationResp, counts, err := h.syncService.GetSyncsPaginated(ctx, input.EnvironmentID, params)
	if err != nil {
		return nil, huma.Error500InternalServerError("Failed to list GitOps syncs: " + err.Error())
	}

	return &ListGitOpsSyncsOutput{
		Body: types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]{
			Success:    true,
			Data:       syncs,
			Counts:     counts,
			Pagination: handlerutil.PaginationResponse(paginationResp),
		},
	}, nil
}

func (h *GitOpsSyncHandler) CreateSync(ctx context.Context, input *CreateGitOpsSyncInput) (*handlerutil.Out[types.GitOpsSync], error) {
	submitted, err := input.SubmittedFields()
	if err != nil {
		return nil, huma.Error400BadRequest("invalid request body", err)
	}
	if lifecycleErr := requireConditionPermissions(ctx, input.EnvironmentID, authz.GitOpsPreDeployConditions, "preDeploy", strconv.FormatBool(hasPreDeployConfig(submitted))); lifecycleErr != nil {
		return nil, lifecycleErr
	}
	if backupErr := requireConditionPermissions(ctx, input.EnvironmentID, authz.GitOpsModeConditions, "mode", input.Body.Mode); backupErr != nil {
		return nil, backupErr
	}

	if input.Body.Mode == types.GitOpsSyncModeBackup && backup.IsSwarmTarget(input.Body.TargetType) {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmStacksRead, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmStacksRead)
		}
		if input.Body.TargetType == backup.SwarmServiceTarget && !permissions.Allows(authz.PermSwarmServicesRead, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesRead)
		}
	}

	if h.syncService.controlPlane && input.Body.Mode == types.GitOpsSyncModeBackup && !backup.IsSwarmTarget(input.Body.TargetType) {
		var body types.ApiResponse[types.GitOpsSync]
		if proxyErr := h.syncService.createHostProjectBackup(ctx, input.EnvironmentID, input.RawBody, &body); proxyErr != nil {
			if status, ok := errors.AsType[*agent.StatusError](proxyErr); ok && status.StatusCode >= http.StatusBadRequest && status.StatusCode <= 599 {
				return nil, huma.NewError(status.StatusCode, "Failed to create Project backup on the deploy host")
			}
			return nil, huma.Error502BadGateway("Failed to create Project backup on the deploy host")
		}
		return &handlerutil.Out[types.GitOpsSync]{Body: body}, nil
	}

	sync, err := h.syncService.CreateSync(ctx, input.EnvironmentID, SyncUpdate{
		Request:   input.Body,
		Submitted: submitted,
		Actor:     handlerutil.CurrentActor(ctx),
	})
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to create GitOps sync: "+err.Error())
	}

	body, mapErr := handlerutil.MapOneAPIResponse[*project.GitOpsSync, types.GitOpsSync](sync, func(err error) string {
		return "Failed to map GitOps sync"
	})
	if mapErr != nil {
		return nil, mapErr
	}

	return &handlerutil.Out[types.GitOpsSync]{
		Body: body,
	}, nil
}

func (h *GitOpsSyncHandler) GetSync(ctx context.Context, input *GetGitOpsSyncInput) (*handlerutil.Out[types.GitOpsSync], error) {
	sync, err := h.syncService.GetSyncByID(ctx, input.EnvironmentID, input.SyncID)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to retrieve GitOps sync")
	}

	body, mapErr := handlerutil.MapOneAPIResponse[*project.GitOpsSync, types.GitOpsSync](sync, func(err error) string {
		return "Failed to map GitOps sync"
	})
	if mapErr != nil {
		return nil, mapErr
	}

	return &handlerutil.Out[types.GitOpsSync]{
		Body: body,
	}, nil
}

func (h *GitOpsSyncHandler) UpdateSync(ctx context.Context, input *UpdateGitOpsSyncInput) (*handlerutil.Out[types.GitOpsSync], error) {
	submitted, err := input.SubmittedFields()
	if err != nil {
		return nil, huma.Error400BadRequest("invalid request body", err)
	}
	if lifecycleErr := requireConditionPermissions(ctx, input.EnvironmentID, authz.GitOpsPreDeployConditions, "preDeploy", strconv.FormatBool(hasPreDeployConfig(submitted))); lifecycleErr != nil {
		return nil, lifecycleErr
	}
	if backupErr := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); backupErr != nil {
		return nil, backupErr
	}

	sync, err := h.syncService.UpdateSync(ctx, input.EnvironmentID, input.SyncID, SyncUpdate{
		Request:   input.Body,
		Submitted: submitted,
		Actor:     handlerutil.CurrentActor(ctx),
	})
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to update GitOps sync: "+err.Error())
	}

	body, mapErr := handlerutil.MapOneAPIResponse[*project.GitOpsSync, types.GitOpsSync](sync, func(err error) string {
		return "Failed to map GitOps sync"
	})
	if mapErr != nil {
		return nil, mapErr
	}

	return &handlerutil.Out[types.GitOpsSync]{
		Body: body,
	}, nil
}

func (h *GitOpsSyncHandler) DeleteSync(ctx context.Context, input *DeleteGitOpsSyncInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
		return nil, err
	}
	actor := handlerutil.CurrentActor(ctx)

	if err := h.syncService.DeleteSync(ctx, input.EnvironmentID, input.SyncID, SyncDelete{Actor: actor}); err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to delete GitOps sync")
	}

	return handlerutil.MessageOutput("Sync deleted successfully", ""), nil
}

func (h *GitOpsSyncHandler) ImportComposeSource(ctx context.Context, input *ImportGitComposeSourceInput) (*handlerutil.Out[types.GitComposeSourceImportResponse], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermGitReposRead, "") {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermGitReposRead)
	}
	source, err := h.syncService.ImportComposeSource(ctx, input.EnvironmentID, input.Body, handlerutil.CurrentActor(ctx))
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to import Compose source: "+err.Error())
	}
	return &handlerutil.Out[types.GitComposeSourceImportResponse]{
		Body: types.ApiResponse[types.GitComposeSourceImportResponse]{Success: true, Data: *source},
	}, nil
}

func (h *GitOpsSyncHandler) ReviewComposeSource(ctx context.Context, input *ImportGitComposeSourceInput) (*handlerutil.Out[types.StackImportReview], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermGitReposRead, "") {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermGitReposRead)
	}
	review, err := h.syncService.ReviewComposeSource(ctx, input.EnvironmentID, input.Body)
	if err != nil {
		return nil, huma.NewError(common.ToAPIError(err).HTTPStatus(), "Failed to review Compose source: "+err.Error())
	}
	return &handlerutil.Out[types.StackImportReview]{Body: types.ApiResponse[types.StackImportReview]{Success: true, Data: *review}}, nil
}

func (h *GitOpsSyncHandler) ReviewImportedStack(ctx context.Context, input *ImportGitStackSourceInput) (*handlerutil.Out[types.StackImportReview], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermGitReposRead, "") {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermGitReposRead)
	}
	review, err := h.syncService.ReviewImportedStack(ctx, input.EnvironmentID, input.Body)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to review stack source: "+err.Error())
	}
	return &handlerutil.Out[types.StackImportReview]{
		Body: types.ApiResponse[types.StackImportReview]{Success: true, Data: *review},
	}, nil
}

func (h *GitOpsSyncHandler) ImportStackSource(ctx context.Context, input *ImportGitStackSourceInput) (*handlerutil.Out[types.SwarmStackSource], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermGitReposRead, "") {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermGitReposRead)
	}

	source, err := h.syncService.ImportStackSource(ctx, input.EnvironmentID, input.Body)
	if err != nil {
		if errdefs.IsAlreadyExists(err) {
			return nil, huma.Error409Conflict("Swarm stack source already exists")
		}
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to import stack source: "+err.Error())
	}
	return &handlerutil.Out[types.SwarmStackSource]{
		Body: types.ApiResponse[types.SwarmStackSource]{Success: true, Data: *source},
	}, nil
}

func (h *GitOpsSyncHandler) PerformSync(ctx context.Context, input *GitOpsSyncActionInput) (*handlerutil.Out[types.GitOpsSyncResult], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
		return nil, err
	}
	actor := handlerutil.CurrentActor(ctx)

	result, err := h.syncService.PerformSync(ctx, SyncRequest{
		EnvironmentID: input.EnvironmentID,
		SyncID:        input.SyncID,
		Actor:         actor,
	})
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to perform GitOps sync: "+err.Error())
	}

	return &handlerutil.Out[types.GitOpsSyncResult]{
		Body: types.ApiResponse[types.GitOpsSyncResult]{
			Success: result.Success,
			Data:    *result,
		},
	}, nil
}

func (h *GitOpsSyncHandler) GetStatus(ctx context.Context, input *GetSyncStatusInput) (*handlerutil.Out[types.GitOpsSyncStatus], error) {
	status, err := h.syncService.GetSyncStatus(ctx, input.EnvironmentID, input.SyncID)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to get GitOps sync status")
	}

	return &handlerutil.Out[types.GitOpsSyncStatus]{
		Body: types.ApiResponse[types.GitOpsSyncStatus]{
			Success: true,
			Data:    *status,
		},
	}, nil
}

func (h *GitOpsSyncHandler) BrowseFiles(ctx context.Context, input *BrowseSyncFilesInput) (*handlerutil.Out[types.GitOpsBrowseResponse], error) {
	if input.Revision != "" {
		if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
			return nil, err
		}
	}
	response, err := h.syncService.BrowseFiles(ctx, input.EnvironmentID, input.SyncID, input.Path, input.Revision)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to browse GitOps sync files")
	}

	return &handlerutil.Out[types.GitOpsBrowseResponse]{
		Body: types.ApiResponse[types.GitOpsBrowseResponse]{
			Success: true,
			Data:    *response,
		},
	}, nil
}

func (h *GitOpsSyncHandler) ReadBackupFile(ctx context.Context, input *BrowseSyncFilesInput) (*handlerutil.Out[types.GitRepositoryFilePreview], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
		return nil, err
	}
	content, err := h.syncService.ReadBackupPreview(ctx, input.EnvironmentID, input.SyncID, input.Path, input.Revision)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to preview backup file", err)
	}
	return &handlerutil.Out[types.GitRepositoryFilePreview]{
		Body: types.ApiResponse[types.GitRepositoryFilePreview]{
			Success: true,
			Data:    types.GitRepositoryFilePreview{Content: content},
		},
	}, nil
}

func (h *GitOpsSyncHandler) PreviewBackup(ctx context.Context, input *BackupPreviewInput) (*handlerutil.Out[types.GitOpsBackupPreview], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
		return nil, err
	}
	preview, err := h.syncService.PreviewBackup(ctx, input.EnvironmentID, input.SyncID)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to preview Git backup: "+err.Error())
	}

	return &handlerutil.Out[types.GitOpsBackupPreview]{
		Body: types.ApiResponse[types.GitOpsBackupPreview]{
			Success: true,
			Data:    *preview,
		},
	}, nil
}

func (h *GitOpsSyncHandler) BackupHistory(ctx context.Context, input *BackupHistoryInput) (*handlerutil.Out[types.GitOpsBackupHistoryResponse], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
		return nil, err
	}
	history, err := h.syncService.GetBackupHistory(ctx, input.EnvironmentID, input.SyncID, min(input.Limit, maxBackupHistoryLimit))
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to load Git backup history: "+err.Error())
	}

	return &handlerutil.Out[types.GitOpsBackupHistoryResponse]{
		Body: types.ApiResponse[types.GitOpsBackupHistoryResponse]{
			Success: true,
			Data:    *history,
		},
	}, nil
}

func (h *GitOpsSyncHandler) BackupRevision(ctx context.Context, input *BackupRevisionInput) (*handlerutil.Out[types.GitOpsBackupRevision], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsSyncModeConditions); err != nil {
		return nil, err
	}
	revision, err := h.syncService.GetBackupRevision(ctx, input.EnvironmentID, input.SyncID, input.Commit)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to load Git backup revision: "+err.Error())
	}

	return &handlerutil.Out[types.GitOpsBackupRevision]{
		Body: types.ApiResponse[types.GitOpsBackupRevision]{
			Success: true,
			Data:    *revision,
		},
	}, nil
}

func (h *GitOpsSyncHandler) RestoreBackupCopy(ctx context.Context, input *RestoreBackupCopyInput) (*handlerutil.Out[types.GitOpsBackupRestoreResponse], error) {
	record, err := h.syncService.getBackupSync(ctx, input.EnvironmentID, input.SyncID)
	if err != nil {
		return nil, huma.NewError(common.ToAPIError(err).HTTPStatus(), "Failed to retrieve Resource backup")
	}
	if permissionErr := requireConditionPermissions(ctx, input.EnvironmentID, authz.GitOpsSyncModeConditions, "mode", record.Mode); permissionErr != nil {
		return nil, permissionErr
	}
	permissions, _ := middleware.PermissionsFromContext(ctx)
	required := []string{authz.PermProjectsCreate}
	if backup.IsSwarmTarget(record.TargetType) {
		required = []string{authz.PermSwarmStacksCreate}
		if record.TargetType == backup.SwarmServiceTarget {
			required = append(required, authz.PermSwarmServicesCreate)
		}
	}
	for _, permission := range required {
		if !permissions.Allows(permission, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + permission)
		}
	}

	restoreCtx, cancel := context.WithTimeout(ctx, defaultGitSyncTimeout)
	defer cancel()
	restored, err := h.syncService.backup.RestoreCopy(restoreCtx, record, input.Body, handlerutil.CurrentActor(ctx))
	if err != nil {
		if errdefs.IsAlreadyExists(err) {
			return nil, huma.Error409Conflict("A saved workload already uses that name")
		}
		return nil, huma.NewError(common.ToAPIError(err).HTTPStatus(), "Failed to restore backup copy: "+err.Error())
	}
	return &handlerutil.Out[types.GitOpsBackupRestoreResponse]{Body: types.ApiResponse[types.GitOpsBackupRestoreResponse]{
		Success: true, Data: *restored,
	}}, nil
}

func (h *GitOpsSyncHandler) ResolveBackupConflict(ctx context.Context, input *ResolveBackupConflictInput) (*handlerutil.Out[types.GitOpsSyncResult], error) {
	if err := h.requireBackupSyncPermission(ctx, input.EnvironmentID, input.SyncID, authz.GitOpsBackupResolveConditions); err != nil {
		return nil, err
	}
	actor := handlerutil.CurrentActor(ctx)

	result, err := h.syncService.ResolveBackupConflict(ctx, input.EnvironmentID, input.SyncID, input.Body, actor)
	if err != nil {
		apiErr := common.ToAPIError(err)
		return nil, huma.NewError(apiErr.HTTPStatus(), "Failed to resolve Git backup conflict: "+err.Error())
	}

	return &handlerutil.Out[types.GitOpsSyncResult]{
		Body: types.ApiResponse[types.GitOpsSyncResult]{
			Success: result.Success,
			Data:    *result,
		},
	}, nil
}
