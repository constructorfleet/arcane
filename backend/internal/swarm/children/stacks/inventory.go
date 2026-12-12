package stacks

import (
	"context"
	"maps"
	"slices"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

func (h *Handler) ManagedStorage(ctx context.Context, input *struct {
	EnvironmentID string `path:"id"`
},
) (*handlerutil.Out[types.ManagedSwarmStorage], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	inventory, err := h.service.storageInventory(ctx, input.EnvironmentID)
	if err != nil {
		return nil, h.mapError(err, "Failed to read managed storage")
	}
	if permissions.Allows(authz.PermSwarmServicesRead, input.EnvironmentID) {
		inventory.Services, err = h.service.ListIndependentSources(ctx, input.EnvironmentID)
		if err != nil {
			return nil, h.mapError(err, "Failed to list saved services")
		}
	}
	if !permissions.Allows(authz.PermGitReposRead, "") {
		inventory.RepositoryID = ""
	}
	return &handlerutil.Out[types.ManagedSwarmStorage]{Body: types.ApiResponse[types.ManagedSwarmStorage]{
		Success: true, Data: inventory,
	}}, nil
}

func (s *Service) storageInventory(ctx context.Context, env string) (types.ManagedSwarmStorage, error) {
	ctx, scopeErr := s.sourceScope(ctx, env)
	if scopeErr != nil {
		return types.ManagedSwarmStorage{}, scopeErr
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	root, directories := s.stackSourceDirectories(ctx, env)
	result := types.ManagedSwarmStorage{Backend: "filesystem", Directory: root, StackDirectory: directories[0]}
	_, serviceDirectories := s.stackSourceDirectories(IndependentServiceSource(ctx, true), env)
	result.ServiceDirectory = serviceDirectories[0]
	store, err := s.sourceStore(ctx, env)
	if err != nil {
		return result, err
	}
	if store != nil {
		if refreshErr := store.refresh(ctx); refreshErr != nil {
			return result, refreshErr
		}
		result.Backend = "git"
		result.Branch = store.branch.Short()
		if store.upstream.IsBranch() {
			result.Branch = store.upstream.Short()
		}
		result.RepositoryID = store.repositoryID
	}
	stacks, err := s.listPersistedStackSources(ctx, env)
	if err != nil {
		return result, err
	}
	result.Stacks = slices.Sorted(maps.Keys(stacks))
	return result, nil
}
