package stacks

import (
	"context"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/types/v3"
)

type (
	Handler struct {
		service   *Service
		reconcile func(context.Context, string, string, types.StackImportReconciliation) (*types.StackImportResult, error)
		audit     func(ctx context.Context, environmentID, action, resourceType, resourceID, resourceName string, metadata map[string]any)
		mapError  func(err error, fallback string) error
	}

	ListSwarmStacksInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Search        string `query:"search" doc:"Search query"`
		Sort          string `query:"sort" doc:"Column to sort by"`
		Order         string `query:"order" default:"asc" doc:"Sort direction (asc or desc)"`
		Start         int    `query:"start" default:"0" doc:"Start index for pagination"`
		Limit         int    `query:"limit" default:"20" doc:"Number of items per page"`
	}

	DeploySwarmStackInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.SwarmStackDeployRequest
	}

	ContinuousDeploymentInput struct {
		GetSwarmStackInput
		Body types.SwarmStackContinuousDeployment
	}

	GetSwarmStackInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
	}

	GetObservedStackInput struct {
		GetSwarmStackInput
		ServiceID      string `query:"serviceId" doc:"ID of a standalone Swarm service to onboard"`
		RecoverConfigs bool   `query:"recoverConfigs" doc:"Recover readable configs as files when onboarding"`
		AdoptConfigs   bool   `query:"adoptConfigs" doc:"Include stack-owned config files for onboarding"`
		ServiceSource  bool   `query:"serviceSource" doc:"Target an independent Swarm service source"`
	}

	GetSwarmStackSourceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
		ServiceSource bool   `query:"serviceSource" doc:"Target an independent Swarm service source"`
	}

	GetSwarmStackSourceSecretInput struct {
		File string `query:"file" required:"true" maxLength:"512" doc:"Path to a saved stack file under secrets/"`
		GetSwarmStackSourceInput
	}

	SwarmStackSourceSecretOutput struct {
		CacheControl string `header:"Cache-Control"`
		Body         types.ApiResponse[types.SwarmSyncFile]
	}

	ReconcileStackImportInput struct {
		GetSwarmStackInput
		Body types.StackImportReconciliation
	}

	CreateSwarmStackSourceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
		Body          types.SwarmStackSource
		ServiceSource bool `query:"serviceSource" doc:"Target an independent Swarm service source"`
	}

	UpdateSwarmStackSourceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
		types.Update[types.SwarmStackSource]
		ServiceSource bool `query:"serviceSource" doc:"Target an independent Swarm service source"`
	}

	DeleteSwarmStackInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
		ServiceSource bool   `query:"serviceSource" doc:"Target an independent Swarm service source"`
	}

	ListSwarmStackServicesInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
		Search        string `query:"search" doc:"Search query"`
		Sort          string `query:"sort" doc:"Column to sort by"`
		Order         string `query:"order" default:"asc" doc:"Sort direction (asc or desc)"`
		Start         int    `query:"start" default:"0" doc:"Start index for pagination"`
		Limit         int    `query:"limit" default:"20" doc:"Number of items per page"`
	}

	ListSwarmStackTasksInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Name          string `path:"name" doc:"Stack name"`
		Search        string `query:"search" doc:"Search query"`
		Sort          string `query:"sort" doc:"Column to sort by"`
		Order         string `query:"order" default:"asc" doc:"Sort direction (asc or desc)"`
		Start         int    `query:"start" default:"0" doc:"Start index for pagination"`
		Limit         int    `query:"limit" default:"20" doc:"Number of items per page"`
	}

	RenderSwarmStackConfigInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.SwarmStackRenderConfigRequest
	}
)

func NewHandler(
	service *Service,
	reconcile func(context.Context, string, string, types.StackImportReconciliation) (*types.StackImportResult, error),
	audit func(ctx context.Context, environmentID, action, resourceType, resourceID, resourceName string, metadata map[string]any),
	mapError func(err error, fallback string) error,
) *Handler {
	return &Handler{service: service, reconcile: reconcile, audit: audit, mapError: mapError}
}

func (h *Handler) ListStacks(ctx context.Context, input *ListSwarmStacksInput) (*handlerutil.Page[types.SwarmStackSummary], error) {
	params := handlerutil.PaginationParams(input.Start, input.Limit, input.Sort, input.Order, input.Search)
	if _, ok := httpx.EnvironmentScopeFromContext(ctx); ok {
		body, err := h.service.Aggregate(ctx, params)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to list swarm stacks: " + err.Error())
		}
		return &handlerutil.Page[types.SwarmStackSummary]{Body: body}, nil
	}
	items, paginationResp, err := h.service.ListStacksPaginated(ctx, input.EnvironmentID, params)
	if err != nil {
		return nil, h.mapError(err, "Failed to list swarm stacks: "+err.Error())
	}

	return &handlerutil.Page[types.SwarmStackSummary]{Body: types.Paginated[types.SwarmStackSummary]{Success: true, Data: items, Pagination: handlerutil.PaginationResponse(paginationResp)}}, nil
}

func (h *Handler) DeployStack(ctx context.Context, input *DeploySwarmStackInput) (*handlerutil.Out[types.SwarmStackDeployResponse], error) {
	resp, err := h.service.DeployStack(ctx, input.EnvironmentID, input.Body)
	if err != nil {
		return nil, h.mapError(err, "Failed to deploy swarm stack: "+err.Error())
	}

	h.audit(ctx, input.EnvironmentID, "stack.deploy", "swarm_stack", input.Body.Name, input.Body.Name, map[string]any{"stack": input.Body.Name})

	return &handlerutil.Out[types.SwarmStackDeployResponse]{Body: types.ApiResponse[types.SwarmStackDeployResponse]{Success: true, Data: *resp}}, nil
}

func (h *Handler) GetStack(ctx context.Context, input *GetSwarmStackInput) (*handlerutil.Out[types.SwarmStackInspect], error) {
	stack, err := h.service.GetStack(ctx, input.EnvironmentID, input.Name)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack not found")
		}
		return nil, h.mapError(err, "Failed to inspect swarm stack")
	}

	return &handlerutil.Out[types.SwarmStackInspect]{Body: types.ApiResponse[types.SwarmStackInspect]{Success: true, Data: *stack}}, nil
}

func (h *Handler) ListIndependentSources(ctx context.Context, input *struct {
	EnvironmentID string `path:"id"`
},
) (*handlerutil.Out[[]string], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermSwarmStacksRead, input.EnvironmentID) {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmStacksRead)
	}
	names, err := h.service.ListIndependentSources(ctx, input.EnvironmentID)
	if err != nil {
		return nil, h.mapError(err, "Failed to list saved service sources")
	}
	return &handlerutil.Out[[]string]{Body: types.ApiResponse[[]string]{Success: true, Data: names}}, nil
}

func (h *Handler) GetObservedCompose(ctx context.Context, input *GetObservedStackInput) (*handlerutil.Out[types.SwarmObservedCompose], error) {
	if input.ServiceSource {
		ctx = IndependentServiceSource(ctx, true)
	}
	permissions, _ := middleware.PermissionsFromContext(ctx)
	if !permissions.Allows(authz.PermSwarmServicesRead, input.EnvironmentID) {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesRead)
	}
	if (input.AdoptConfigs || input.RecoverConfigs) && !permissions.Allows(authz.PermSwarmConfigsRead, input.EnvironmentID) {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmConfigsRead)
	}
	observed, err := h.service.ObservedCompose(ctx, observedComposeOptions{
		StackName: input.Name, ServiceID: input.ServiceID, AdoptConfigs: input.AdoptConfigs, RecoverConfigs: input.RecoverConfigs,
	})
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("No running Swarm stack found")
		}
		return nil, h.mapError(err, "Failed to read observed Compose")
	}
	return &handlerutil.Out[types.SwarmObservedCompose]{Body: types.ApiResponse[types.SwarmObservedCompose]{Success: true, Data: *observed}}, nil
}

func (h *Handler) GetStackSource(ctx context.Context, input *GetSwarmStackSourceInput) (*handlerutil.Out[types.SwarmStackSource], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesRead, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesRead)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	source, err := h.service.GetStackSource(ctx, input.EnvironmentID, input.Name)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack source not found")
		}
		return nil, h.mapError(err, "Failed to load swarm stack source")
	}

	return &handlerutil.Out[types.SwarmStackSource]{Body: types.ApiResponse[types.SwarmStackSource]{Success: true, Data: *source}}, nil
}

func (h *Handler) GetStackSourceSecret(ctx context.Context, input *GetSwarmStackSourceSecretInput) (*SwarmStackSourceSecretOutput, error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesRead, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesRead)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	permissions, _ := middleware.PermissionsFromContext(ctx)
	permission := authz.PermSwarmSecretsRead
	if strings.HasPrefix(input.File, "files/") {
		permission = authz.PermSwarmConfigsRead
	}
	if !permissions.Allows(permission, input.EnvironmentID) {
		return nil, huma.Error403Forbidden("permission denied: " + permission)
	}
	file, err := h.service.ReadStackSourceSecret(ctx, input.EnvironmentID, input.Name, input.File)
	if errdefs.IsNotFound(err) {
		return nil, huma.Error404NotFound("Protected stack file not found")
	}
	if err != nil {
		return nil, h.mapError(err, "Failed to reveal stack file")
	}
	return &SwarmStackSourceSecretOutput{
		CacheControl: "no-store",
		Body:         types.ApiResponse[types.SwarmSyncFile]{Success: true, Data: *file},
	}, nil
}

func (h *Handler) ReconcileStackImport(ctx context.Context, input *ReconcileStackImportInput) (*handlerutil.Out[types.StackImportResult], error) {
	result, err := h.reconcile(ctx, input.EnvironmentID, input.Name, input.Body)
	if err != nil {
		return nil, h.mapError(err, "Failed to reconcile stack source")
	}
	return &handlerutil.Out[types.StackImportResult]{
		Body: types.ApiResponse[types.StackImportResult]{Success: true, Data: *result},
	}, nil
}

func (h *Handler) CreateStackSource(ctx context.Context, input *CreateSwarmStackSourceInput) (*handlerutil.Out[types.SwarmStackSource], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesCreate, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesCreate)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	if strings.TrimSpace(input.Body.ComposeContent) == "" {
		return nil, huma.Error400BadRequest("Stack compose source is required")
	}
	source, err := h.service.CreateStackSource(ctx, input.EnvironmentID, input.Name, input.Body)
	if err != nil {
		if errdefs.IsAlreadyExists(err) {
			return nil, huma.Error409Conflict("Swarm stack source already exists")
		}
		return nil, h.mapError(err, "Failed to save swarm stack source")
	}

	h.audit(ctx, input.EnvironmentID, "stack.source.create", "swarm_stack", source.Name, source.Name, map[string]any{"stack": source.Name})
	return &handlerutil.Out[types.SwarmStackSource]{Body: types.ApiResponse[types.SwarmStackSource]{Success: true, Data: *source}}, nil
}

func (h *Handler) UpdateStackSource(ctx context.Context, input *UpdateSwarmStackSourceInput) (*handlerutil.Out[types.SwarmStackSource], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesUpdate, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesUpdate)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	submitted, err := input.SubmittedFields()
	if err != nil {
		return nil, huma.Error400BadRequest("invalid request body")
	}

	source, err := h.service.UpdateStackSource(ctx, input.EnvironmentID, input.Name, StackSourceUpdate{
		Source:    input.Body,
		Submitted: submitted,
	})
	if err != nil {
		return nil, h.mapError(err, "Failed to update swarm stack source")
	}

	h.audit(ctx, input.EnvironmentID, "stack.source.update", "swarm_stack", input.Name, input.Name, map[string]any{"stack": input.Name})

	return &handlerutil.Out[types.SwarmStackSource]{Body: types.ApiResponse[types.SwarmStackSource]{Success: true, Data: *source}}, nil
}

func (h *Handler) DeleteStack(ctx context.Context, input *DeleteSwarmStackInput) (*handlerutil.Out[types.MessageResponse], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesDelete, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesDelete)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	if err := h.service.RemoveStack(ctx, input.EnvironmentID, input.Name); err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack not found")
		}
		return nil, h.mapError(err, "Failed to remove swarm stack")
	}

	h.audit(ctx, input.EnvironmentID, "stack.delete", "swarm_stack", input.Name, input.Name, map[string]any{"stack": input.Name})

	return handlerutil.MessageOutput("Swarm stack removed successfully", ""), nil
}

func (h *Handler) UpStack(ctx context.Context, input *DeleteSwarmStackInput) (*handlerutil.Out[types.MessageResponse], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesCreate, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesCreate)
		}
		if !permissions.Allows(authz.PermSwarmServicesUpdate, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesUpdate)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	if err := h.service.UpStack(ctx, input.EnvironmentID, input.Name); err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack not found")
		}
		return nil, h.mapError(err, "Failed to bring up swarm stack")
	}

	h.audit(ctx, input.EnvironmentID, "stack.up", "swarm_stack", input.Name, input.Name, map[string]any{"stack": input.Name})

	return handlerutil.MessageOutput("Swarm stack brought up successfully", ""), nil
}

func (h *Handler) DownStack(ctx context.Context, input *DeleteSwarmStackInput) (*handlerutil.Out[types.MessageResponse], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesDelete, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesDelete)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	if err := h.service.DownStack(ctx, input.EnvironmentID, input.Name); err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack not found")
		}
		return nil, h.mapError(err, "Failed to bring down swarm stack")
	}

	h.audit(ctx, input.EnvironmentID, "stack.down", "swarm_stack", input.Name, input.Name, map[string]any{"stack": input.Name})

	return handlerutil.MessageOutput("Swarm stack brought down successfully", ""), nil
}

func (h *Handler) ListStackServices(ctx context.Context, input *ListSwarmStackServicesInput) (*handlerutil.Page[types.SwarmServiceSummary], error) {
	params := handlerutil.PaginationParams(input.Start, input.Limit, input.Sort, input.Order, input.Search)
	items, paginationResp, err := h.service.ListStackServicesPaginated(ctx, input.EnvironmentID, input.Name, params)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack not found")
		}
		return nil, h.mapError(err, "Failed to list swarm stack services")
	}

	return &handlerutil.Page[types.SwarmServiceSummary]{Body: types.Paginated[types.SwarmServiceSummary]{Success: true, Data: items, Pagination: handlerutil.PaginationResponse(paginationResp)}}, nil
}

func (h *Handler) ListStackTasks(ctx context.Context, input *ListSwarmStackTasksInput) (*handlerutil.Page[types.SwarmTaskSummary], error) {
	params := handlerutil.PaginationParams(input.Start, input.Limit, input.Sort, input.Order, input.Search)
	items, paginationResp, err := h.service.ListStackTasksPaginated(ctx, input.EnvironmentID, input.Name, params)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack not found")
		}
		return nil, h.mapError(err, "Failed to list swarm stack tasks")
	}

	return &handlerutil.Page[types.SwarmTaskSummary]{Body: types.Paginated[types.SwarmTaskSummary]{Success: true, Data: items, Pagination: handlerutil.PaginationResponse(paginationResp)}}, nil
}

func (h *Handler) RenderStackConfig(ctx context.Context, input *RenderSwarmStackConfigInput) (*handlerutil.Out[types.SwarmStackRenderConfigResponse], error) {
	resp, err := h.service.RenderStackConfig(ctx, input.EnvironmentID, input.Body)
	if err != nil {
		return nil, h.mapError(err, "Failed to render swarm stack config")
	}

	return &handlerutil.Out[types.SwarmStackRenderConfigResponse]{Body: types.ApiResponse[types.SwarmStackRenderConfigResponse]{Success: true, Data: *resp}}, nil
}

func (h *Handler) ListContinuousDeployments(ctx context.Context, input *ListSwarmStacksInput) (*handlerutil.Out[[]types.SwarmStackDeploymentRule], error) {
	rules, err := h.service.ContinuousDeploymentRules(ctx, input.EnvironmentID)
	if err != nil {
		return nil, h.mapError(err, "Failed to list continuous deployments")
	}
	return &handlerutil.Out[[]types.SwarmStackDeploymentRule]{
		Body: types.ApiResponse[[]types.SwarmStackDeploymentRule]{Success: true, Data: rules},
	}, nil
}

func (h *Handler) DeleteContinuousDeployment(ctx context.Context, input *GetSwarmStackInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.service.RemoveContinuousDeployment(ctx, input.EnvironmentID, input.Name); err != nil {
		return nil, h.mapError(err, "Failed to remove continuous deployment")
	}
	h.audit(ctx, input.EnvironmentID, "stack.continuous-deployment.delete", "swarm_stack", input.Name, input.Name, nil)
	return handlerutil.MessageOutput("Deployment rule removed", ""), nil
}

func (h *Handler) GetContinuousDeployment(ctx context.Context, input *GetSwarmStackInput) (*handlerutil.Out[types.SwarmStackContinuousDeployment], error) {
	policy, err := h.service.ContinuousDeployment(ctx, input.EnvironmentID, input.Name)
	if err != nil {
		return nil, h.mapError(err, "Failed to load continuous deployment")
	}
	return &handlerutil.Out[types.SwarmStackContinuousDeployment]{Body: types.ApiResponse[types.SwarmStackContinuousDeployment]{
		Success: true, Data: policy,
	}}, nil
}

func (h *Handler) SetContinuousDeployment(ctx context.Context, input *ContinuousDeploymentInput) (*handlerutil.Out[types.SwarmStackContinuousDeployment], error) {
	if err := h.service.SetContinuousDeployment(ctx, input.EnvironmentID, input.Name, input.Body); err != nil {
		if errdefs.IsNotFound(err) {
			return nil, huma.Error404NotFound("Swarm stack source not found")
		}
		return nil, h.mapError(err, "Failed to save continuous deployment")
	}
	input.Body.Configured = true
	h.audit(ctx, input.EnvironmentID, "stack.continuous-deployment.update", "swarm_stack", input.Name, input.Name, map[string]any{"enabled": input.Body.Enabled})
	return &handlerutil.Out[types.SwarmStackContinuousDeployment]{Body: types.ApiResponse[types.SwarmStackContinuousDeployment]{
		Success: true, Data: input.Body,
	}}, nil
}

func (h *Handler) PruneFileVersions(ctx context.Context, input *GetSwarmStackInput) (*handlerutil.Out[types.SwarmStackPruneReport], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	for _, permission := range []string{authz.PermSwarmConfigsDelete, authz.PermSwarmSecretsDelete} {
		if !permissions.Allows(permission, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + permission)
		}
	}
	report, err := h.service.pruneFileVersions(ctx, input.EnvironmentID, input.Name)
	if err != nil {
		return nil, h.mapError(err, "Failed to prune unused configs and secrets")
	}
	h.audit(ctx, input.EnvironmentID, "stack.file-versions.prune", "swarm_stack", input.Name, input.Name, map[string]any{})
	return &handlerutil.Out[types.SwarmStackPruneReport]{Body: types.ApiResponse[types.SwarmStackPruneReport]{
		Success: true, Data: report,
	}}, nil
}
