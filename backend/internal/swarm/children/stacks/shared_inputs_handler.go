package stacks

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

func registerSharedInputs(api huma.API, h *Handler) {
	const catalog = "/agents/{id}/swarm/stack-inputs"
	handlerutil.RegisterSecured(api, handlerutil.Operation("list-stack-shared-inputs", http.MethodGet, catalog,
		"List shared stack inputs", "Read shared inputs and their backing file bindings", "Swarm"),
		authz.PermSwarmStacksRead, h.listSharedInputs)
	handlerutil.RegisterSecured(api, handlerutil.Operation("save-stack-shared-input", http.MethodPut, catalog,
		"Save a shared stack input", "Write the updated value to every inheriting saved bundle", "Swarm"),
		authz.PermSwarmStacksUpdate, h.saveSharedInput)
	handlerutil.RegisterSecured(api, handlerutil.Operation("save-stack-input-binding", http.MethodPut, "/agents/{id}/swarm/stacks/{name}/source/input",
		"Save a stack input binding", "Materialize an inherited input or a stack-local override in the saved bundle", "Swarm"),
		authz.PermSwarmStacksUpdate, h.saveInputBinding)
}

func (h *Handler) listSharedInputs(ctx context.Context, input *types.EnvironmentInput) (*handlerutil.Out[[]types.StackSharedInput], error) {
	values, err := h.service.ListSharedInputs(ctx, input.EnvironmentID)
	if err != nil {
		return nil, h.mapError(err, "Failed to list shared stack inputs")
	}
	return &handlerutil.Out[[]types.StackSharedInput]{Body: types.ApiResponse[[]types.StackSharedInput]{Success: true, Data: values}}, nil
}

func (h *Handler) saveSharedInput(ctx context.Context, input *struct {
	types.EnvironmentInput
	Body types.StackSharedInputWrite
},
) (*handlerutil.Out[[]types.StackSharedInput], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	values, err := h.service.saveSharedInput(ctx, input.EnvironmentID, input.Body, permissions.Allows(authz.PermSwarmServicesUpdate, input.EnvironmentID))
	if err != nil {
		return nil, h.mapError(err, "Failed to update shared stack input")
	}
	h.audit(ctx, input.EnvironmentID, "stack.input.save", "swarm_stack_input", input.Body.Key, input.Body.Key, nil)
	return &handlerutil.Out[[]types.StackSharedInput]{Body: types.ApiResponse[[]types.StackSharedInput]{Success: true, Data: values}}, nil
}

func (h *Handler) saveInputBinding(ctx context.Context, input *struct {
	Body types.StackInputBindingWrite
	GetSwarmStackSourceInput
},
) (*handlerutil.Out[types.MessageResponse], error) {
	if input.ServiceSource {
		permissions, _ := middleware.PermissionsFromContext(ctx)
		if !permissions.Allows(authz.PermSwarmServicesUpdate, input.EnvironmentID) {
			return nil, huma.Error403Forbidden("permission denied: " + authz.PermSwarmServicesUpdate)
		}
		ctx = IndependentServiceSource(ctx, true)
	}
	if err := h.service.SaveInputBinding(ctx, input.EnvironmentID, input.Name, input.Body); err != nil {
		return nil, h.mapError(err, "Failed to save stack input binding")
	}
	h.audit(ctx, input.EnvironmentID, "stack.input.bind", "swarm_stack", input.Name, input.Name, map[string]any{"path": input.Body.Path, "input": input.Body.Key})
	return handlerutil.MessageOutput("Saved stack input binding", ""), nil
}
