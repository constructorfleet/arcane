package stacks

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/danielgtaylor/huma/v2"
	"github.com/moby/moby/api/types/swarm"
	"github.com/moby/moby/client"

	"kit.getarcane.app/acfs"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type UpdateSwarmServiceImageInput struct {
	EnvironmentID string `path:"id" doc:"Environment ID"`
	ServiceID     string `path:"serviceId" doc:"Service ID"`
}

func registerSwarmImageRefresh(api huma.API, h *Handler) {
	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-swarm-stack-images",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/swarm/stacks/{name}/update-images",
		Summary:     "Refresh the current image tags of a managed stack",
		Tags:        []string{"Swarm"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSwarmStacksUpdate, h.UpdateStackImages)
	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-swarm-service-image",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/swarm/services/{serviceId}/update-image",
		Summary:     "Refresh the current image tag of a managed service",
		Tags:        []string{"Swarm"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSwarmServicesUpdate, h.UpdateServiceImage)
}

func (h *Handler) UpdateStackImages(ctx context.Context, input *GetSwarmStackInput) (*handlerutil.Out[types.SwarmImageRefreshResult], error) {
	result, err := h.service.updateStackImages(ctx, input.EnvironmentID, input.Name)
	if err != nil {
		return nil, h.mapError(err, "Failed to update Swarm stack images")
	}
	h.audit(ctx, input.EnvironmentID, "stack.images.update", "swarm_stack", input.Name, input.Name, map[string]any{"updated": result.Updated})
	return &handlerutil.Out[types.SwarmImageRefreshResult]{Body: types.ApiResponse[types.SwarmImageRefreshResult]{Success: true, Data: result}}, nil
}

func (h *Handler) UpdateServiceImage(ctx context.Context, input *UpdateSwarmServiceImageInput) (*handlerutil.Out[types.SwarmImageRefreshResult], error) {
	result, err := h.service.updateServiceImage(ctx, input.EnvironmentID, input.ServiceID)
	if err != nil {
		return nil, h.mapError(err, "Failed to update Swarm service image")
	}
	h.audit(ctx, input.EnvironmentID, "service.image.update", "swarm_service", input.ServiceID, "", map[string]any{"updated": result.Updated})
	return &handlerutil.Out[types.SwarmImageRefreshResult]{Body: types.ApiResponse[types.SwarmImageRefreshResult]{Success: true, Data: result}}, nil
}

func (s *Service) requireImageRefreshBundle(ctx context.Context, environmentID, name string) error {
	if err := libswarm.ValidateStackName(name); err != nil {
		return err
	}
	store, err := s.sourceStore(ctx, environmentID)
	if err != nil {
		return err
	}
	if refreshErr := store.refresh(ctx); refreshErr != nil {
		return refreshErr
	}
	_, dir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, name)
	if err != nil {
		return err
	}
	compose, err := stackComposePath(ctx, dir, "")
	if err != nil {
		return err
	}
	exists, err := (acfs.Root{Path: dir}).Exists(ctx, "/"+compose)
	if err != nil {
		return err
	}
	if !exists {
		return errdefs.ErrNotFound
	}
	return nil
}

func (s *Service) updateStackImages(ctx context.Context, environmentID, name string) (types.SwarmImageRefreshResult, error) {
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	name = strings.TrimSpace(name)
	if err := s.ensureManager(ctx); err != nil {
		return types.SwarmImageRefreshResult{}, err
	}
	if err := s.requireImageRefreshBundle(ctx, environmentID, name); err != nil {
		return types.SwarmImageRefreshResult{}, err
	}
	return s.docker.Call(ctx, func(ctx context.Context, cli *client.Client) (types.SwarmImageRefreshResult, error) {
		filter := make(client.Filters).Add("label", types.SwarmStackNamespaceLabel+"="+name)
		list, err := cli.ServiceList(ctx, client.ServiceListOptions{Filters: filter})
		if err != nil {
			return types.SwarmImageRefreshResult{}, err
		}
		var owned []swarm.Service
		for _, item := range list.Items {
			if item.Spec.Labels[types.SwarmStackNamespaceLabel] == name {
				owned = append(owned, item)
			}
		}
		return libswarm.RefreshServiceImages(ctx, cli, owned, s.registryAuth)
	})
}

func (s *Service) updateServiceImage(ctx context.Context, environmentID, id string) (types.SwarmImageRefreshResult, error) {
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	if err := s.ensureManager(ctx); err != nil {
		return types.SwarmImageRefreshResult{}, err
	}
	return s.docker.Call(ctx, func(ctx context.Context, cli *client.Client) (types.SwarmImageRefreshResult, error) {
		inspected, err := cli.ServiceInspect(ctx, id, client.ServiceInspectOptions{})
		if err != nil {
			return types.SwarmImageRefreshResult{}, err
		}
		service := inspected.Service
		owner := service.Spec.Labels[types.SwarmStackNamespaceLabel]
		if owner == "" {
			owner = service.Spec.Labels[types.SwarmServiceSourceLabel]
			ctx = IndependentServiceSource(ctx, true)
		}
		if owner == "" {
			return types.SwarmImageRefreshResult{}, errors.New("onboard the Service before updating its image")
		}
		if bundleErr := s.requireImageRefreshBundle(ctx, environmentID, owner); bundleErr != nil {
			return types.SwarmImageRefreshResult{}, bundleErr
		}
		return libswarm.RefreshServiceImages(ctx, cli, []swarm.Service{service}, s.registryAuth)
	})
}
