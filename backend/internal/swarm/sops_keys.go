package swarm

import (
	"context"
	"encoding/json/v2"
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

	clusterSOPSKeySyncInput struct {
		types.EnvironmentInput
		Body clusterSOPSKeySync
	}

	clusterSOPSKeySync struct {
		ClusterID  string   `json:"clusterId" minLength:"1"`
		Identities []string `json:"identities" minItems:"1" writeOnly:"true"`
	}
)

const agentSOPSPath = "/api/agents/0/swarm/sops-keys/sync"

func registerClusterSOPSKeys(api huma.API, h *SwarmHandler) {
	const keys = "/agents/{id}/swarm/sops-keys"
	list := handlerutil.Operation("list-cluster-sops-keys", http.MethodGet, keys,
		"List cluster SOPS recipients", "List public age recipients registered for the Swarm cluster", "Swarm")
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, list), authz.PermSwarmSecretsRead, h.listClusterSOPSKeys)

	add := handlerutil.Operation("add-cluster-sops-key", http.MethodPost, keys,
		"Add a cluster SOPS key", "Store an age key for the Swarm cluster", "Swarm")
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, add), authz.PermSwarmSecretsUpdate, h.addClusterSOPSKey)

	sync := handlerutil.Operation("sync-cluster-sops-keys", http.MethodPost, keys+"/sync",
		"Sync cluster SOPS keys", "Deliver cluster age keys to a verified deployment agent", "Swarm")
	middleware.RegisterWithPermission(api, middleware.RequireSudo(api, sync), authz.PermSwarmSecretsUpdate, h.receiveClusterSOPSKeys)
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
	s.environmentService.QueueRemoteSync(ctx, "Swarm SOPS keys", s.syncClusterSOPSKeys)
	if input.EnvironmentID != environment.LocalEnvironmentID {
		if syncErr := s.deliverClusterSOPSKeys(ctx, input.EnvironmentID, clusterID); syncErr != nil {
			return nil, huma.Error503ServiceUnavailable("The key was saved, but the selected Swarm manager has not received it. Retry when the manager is reachable.")
		}
	}
	return h.listClusterSOPSKeys(ctx, &input.EnvironmentInput)
}

func (h *SwarmHandler) receiveClusterSOPSKeys(ctx context.Context, input *clusterSOPSKeySyncInput) (*handlerutil.Out[bool], error) {
	s := h.swarmService
	if !s.config.AgentEnabled || input.EnvironmentID != environment.LocalEnvironmentID {
		return nil, huma.Error403Forbidden("The key sync requires a Swarm deployment agent")
	}
	id, err := s.stacks.LocalManagerClusterID(ctx)
	if err != nil || id != input.Body.ClusterID {
		return nil, huma.Error409Conflict("The deployment agent is not a manager of the target cluster")
	}
	for _, identity := range input.Body.Identities {
		if storeErr := s.stacks.StoreClusterSOPSKey(ctx, id, identity); storeErr != nil {
			return nil, mapSwarmServiceError(storeErr, "Could not store the age key")
		}
	}
	return &handlerutil.Out[bool]{Body: types.ApiResponse[bool]{Success: true, Data: true}}, nil
}

func (s *SwarmService) clusterSOPSTarget(ctx context.Context, environmentID string) (string, error) {
	if s.config.AgentEnabled {
		return "", common.Classify(common.ErrForbidden, errors.New("manage cluster keys from the HiveMind control plane"))
	}
	if environmentID == environment.LocalEnvironmentID && !s.config.ControlPlane {
		return s.stacks.LocalManagerClusterID(ctx)
	}
	var remote types.ApiResponse[types.SwarmRuntimeStatus]
	err := s.environmentService.ProxyJSONRequest(ctx, environmentID, http.MethodGet, "/api/agents/0/swarm/status", nil, &remote)
	if err != nil {
		return "", err
	}
	if !remote.Success || !remote.Data.Enabled || remote.Data.ClusterID == "" {
		return "", common.Classify(common.ErrBadRequest, errors.New("select an online Swarm manager"))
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
	created, err := s.stacks.EnsureClusterSOPSKey(ctx, clusterID)
	if err != nil {
		return err
	}
	if created {
		s.environmentService.QueueRemoteSync(ctx, "Swarm SOPS keys", s.syncClusterSOPSKeys)
	}
	if environmentID != environment.LocalEnvironmentID {
		return s.deliverClusterSOPSKeys(ctx, environmentID, clusterID)
	}
	return nil
}

func (s *SwarmService) syncClusterSOPSKeys(ctx context.Context, environmentID string) error {
	available, err := s.stacks.HasClusterSOPSKeys(ctx)
	if err != nil || !available {
		return err
	}
	clusterID, err := s.clusterSOPSTarget(ctx, environmentID)
	if err != nil {
		status, rejected := errors.AsType[*agent.StatusError](err)
		if errors.Is(err, common.ErrBadRequest) || (rejected && status.StatusCode == http.StatusNotFound) {
			return nil
		}
		return err
	}
	return s.deliverClusterSOPSKeys(ctx, environmentID, clusterID)
}

func (s *SwarmService) deliverClusterSOPSKeys(ctx context.Context, environmentID, clusterID string) error {
	keys, _, err := s.stacks.ClusterSOPSIdentities(ctx, clusterID)
	if err != nil || len(keys) == 0 {
		return err
	}
	payload, err := json.Marshal(clusterSOPSKeySync{ClusterID: clusterID, Identities: keys})
	if err != nil {
		return errors.New("could not prepare the cluster's age keys")
	}
	if proxyErr := s.environmentService.ProxyJSONRequest(ctx, environmentID, http.MethodPost, agentSOPSPath, payload, nil); proxyErr != nil {
		// Do not log the rejected body for a write-only request.
		return errors.New("could not synchronize the cluster's age keys")
	}
	return nil
}
