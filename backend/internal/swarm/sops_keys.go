package swarm

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/agent"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	clusterSOPSKeyInput struct {
		types.EnvironmentInput
		Body struct {
			Identity string `json:"identity" writeOnly:"true"`
		}
	}
)

func registerClusterSOPSKeys(api huma.API, h *SwarmHandler) {
	const keys = "/agents/{id}/swarm/sops-keys"
	list := handlerutil.Operation("list-cluster-sops-keys", http.MethodGet, keys,
		"List cluster SOPS recipients", "List public age recipients registered for the Swarm cluster", "Swarm")
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, list), authz.PermSwarmSecretsRead, h.listClusterSOPSKeys)

	add := handlerutil.Operation("add-cluster-sops-key", http.MethodPost, keys,
		"Add a cluster SOPS key", "Store an age key for the Swarm cluster", "Swarm")
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, add), authz.PermSwarmSecretsUpdate, h.addClusterSOPSKey)
}

func (h *SwarmHandler) listClusterSOPSKeys(ctx context.Context, input *types.EnvironmentInput) (*handlerutil.Out[[]string], error) {
	clusterID, err := h.swarmService.clusterSOPSTarget(ctx, input.EnvironmentID)
	if err != nil {
		return nil, mapSwarmServiceError(err, "Could not identify the Swarm cluster")
	}
	keys, err := h.swarmService.stacks.ListClusterSOPSKeys(ctx, clusterID)
	if err != nil {
		return nil, mapSwarmServiceError(err, "Could not list the cluster's age recipients")
	}
	return &handlerutil.Out[[]string]{Body: types.ApiResponse[[]string]{Success: true, Data: keys}}, nil
}

func (h *SwarmHandler) addClusterSOPSKey(ctx context.Context, input *clusterSOPSKeyInput) (*handlerutil.Out[[]string], error) {
	s := h.swarmService
	clusterID, err := s.clusterSOPSTarget(ctx, input.EnvironmentID)
	if err != nil {
		return nil, mapSwarmServiceError(err, "Could not identify the Swarm cluster")
	}
	if storeErr := s.stacks.StoreClusterSOPSKey(ctx, clusterID, input.Body.Identity); storeErr != nil {
		return nil, mapSwarmServiceError(storeErr, "Could not store the age key")
	}
	return h.listClusterSOPSKeys(ctx, &input.EnvironmentInput)
}

func (s *SwarmService) clusterSOPSTarget(ctx context.Context, environmentID string) (string, error) {
	if s.config.AgentEnabled {
		return "", common.Classify(common.ErrForbidden, errors.New("manage cluster keys from the HiveMind control plane"))
	}
	if environmentID == environment.LocalEnvironmentID && !s.config.ControlPlane {
		return s.stacks.LocalManagerClusterID(ctx)
	}
	env, err := s.environmentService.GetEnvironmentByID(ctx, environmentID)
	if err != nil {
		return "", err
	}
	if !env.Enabled {
		return "", common.Classify(common.ErrUnavailable, errors.New("the selected environment is disabled"))
	}
	if s.tunnels != nil && !s.tunnels.Active(environmentID).IsPresent() {
		if env.VerifiedSwarmClusterID != "" {
			return env.VerifiedSwarmClusterID, nil
		}
		return "", common.Classify(common.ErrUnavailable, errors.New("connect a Swarm manager to identify its cluster"))
	}
	var remote types.ApiResponse[types.SwarmRuntimeStatus]
	err = s.environmentService.ProxyJSONRequest(ctx, environmentID, http.MethodGet, "/api/agents/0/swarm/status", nil, &remote)
	if err != nil {
		if transport, ok := errors.AsType[*agent.TransportError](err); ok && transport.Unavailable() && env.VerifiedSwarmClusterID != "" && ctx.Err() == nil {
			return env.VerifiedSwarmClusterID, nil
		}
		return "", err
	}
	if !remote.Success || !remote.Data.Enabled || remote.Data.ClusterID == "" {
		if remote.Success {
			if clearErr := s.environmentService.RecordVerifiedSwarmCluster(ctx, *env, ""); clearErr != nil {
				return "", clearErr
			}
		}
		return "", common.Classify(common.ErrBadRequest, errors.New("select an online Swarm manager"))
	}
	if storeErr := s.environmentService.RecordVerifiedSwarmCluster(ctx, *env, remote.Data.ClusterID); storeErr != nil {
		return "", storeErr
	}
	return remote.Data.ClusterID, nil
}

func (s *SwarmService) ensureImportDeploymentKey(ctx context.Context, environmentID string) error {
	if s.config.AgentEnabled {
		return nil
	}
	if environmentID == "" {
		environmentID = environment.LocalEnvironmentID
	}
	clusterID, err := s.clusterSOPSTarget(ctx, environmentID)
	if err != nil {
		return err
	}
	_, err = s.stacks.EnsureClusterSOPSKey(ctx, clusterID)
	return err
}
