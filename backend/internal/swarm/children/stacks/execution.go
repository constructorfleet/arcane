package stacks

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"

	"github.com/containerd/errdefs"
	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/agent"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type (
	stackExecution struct {
		Operation              string                        `json:"operation,omitempty"`
		ClusterID              string                        `json:"clusterId"`
		SharedVariables        []types.EnvVariable           `json:"sharedVariables,omitempty"`
		VerifiedWorkerReplicas []readinessReplica            `json:"verifiedWorkerReplicas,omitempty"`
		Source                 types.SwarmStackDeployRequest `json:"source"`
		IndependentService     bool                          `json:"independentService,omitempty"`
		AllowServiceAdoption   bool                          `json:"allowServiceAdoption,omitempty"`
		CheckWorkerReplicas    bool                          `json:"checkWorkerReplicas,omitempty"`
	}

	stackExecutionResult struct {
		PruneReport *types.SwarmStackPruneReport `json:"pruneReport,omitempty"`
		Name        string                       `json:"name"`
	}
)

const (
	stackExecutionPath       = "/swarm/stack-execution"
	stackDependencyProblem   = "urn:hivemind:swarm:dependency-pending"
	stackWorkerHealthProblem = "urn:hivemind:swarm:verify-worker-health"
	stackIngressPortProblem  = "urn:hivemind:swarm:ingress-port-conflict"
)

var ingressPortConflictPattern = regexp.MustCompile(`port '([0-9]{1,5})' is already in use by service '([a-zA-Z0-9_.-]+)' \([a-z0-9]+\) as an ingress port$`)

func ingressPortConflictDetail(err error) string {
	match := ingressPortConflictPattern.FindStringSubmatch(err.Error())
	if match == nil {
		return ""
	}
	return fmt.Sprintf("Swarm ingress port %s is already in use by service %s.", match[1], match[2])
}

func registerStackExecution(api huma.API, h *Handler) {
	op := handlerutil.Operation("execute-swarm-stack", http.MethodPost, "/agents/{id}"+stackExecutionPath,
		"Execute a prepared stack deployment", "Apply a deployment supplied by the control plane", "Swarm")
	middleware.RegisterWithPermission(api, middleware.RequireSudo(api, op), authz.PermSwarmStacksUpdate, h.executeStack)
}

func (h *Handler) executeStack(ctx context.Context, input *struct {
	types.EnvironmentInput
	Body stackExecution
},
) (*handlerutil.Out[stackExecutionResult], error) {
	if !h.service.agentMode || input.EnvironmentID != environment.LocalEnvironmentID {
		return nil, huma.Error403Forbidden("Stack execution requires a deployment agent")
	}
	result := stackExecutionResult{Name: input.Body.Source.Name}
	if err := h.service.executeStackOnAgent(ctx, input.Body, &result); err != nil {
		if required, ok := errors.AsType[*workerReadinessRequired](err); ok {
			return nil, &huma.ErrorModel{
				Type: stackWorkerHealthProblem, Title: "Worker health needs verification",
				Status: http.StatusConflict, Detail: required.Error(),
				Errors: []*huma.ErrorDetail{{Location: "replicas", Value: required.Replicas}},
			}
		}
		if pending, ok := errors.AsType[*dependencyPending](err); ok {
			return nil, &huma.ErrorModel{
				Type: stackDependencyProblem, Title: "Stack dependency is pending",
				Status: http.StatusConflict, Detail: pending.Error(),
			}
		}
		if detail := ingressPortConflictDetail(err); detail != "" {
			return nil, &huma.ErrorModel{
				Type: stackIngressPortProblem, Title: "Swarm ingress port is in use",
				Status: http.StatusConflict, Detail: detail,
			}
		}
		return nil, h.mapError(err, "Failed to apply the prepared stack")
	}
	return &handlerutil.Out[stackExecutionResult]{Body: types.ApiResponse[stackExecutionResult]{
		Success: true, Data: result,
	}}, nil
}

func (s *Service) executeStackOnAgent(ctx context.Context, execution stackExecution, result *stackExecutionResult) error {
	cluster, identityErr := s.LocalManagerClusterID(ctx)
	if identityErr != nil {
		return identityErr
	}
	if cluster != execution.ClusterID {
		return common.Classify(common.ErrConflict, errors.New("the deployment agent is not a manager of the target cluster"))
	}
	ctx = IndependentServiceSource(ctx, execution.IndependentService)
	switch execution.Operation {
	case "remove":
		err := s.removeStackRuntime(ctx, environment.LocalEnvironmentID, execution.Source.Name, false)
		if errors.Is(err, errdefs.ErrNotFound) {
			return nil
		}
		return err
	case "down":
		return s.removeStackRuntime(ctx, environment.LocalEnvironmentID, execution.Source.Name, true)
	case "prune":
		docker, dockerErr := s.docker.GetClient(ctx)
		if dockerErr != nil {
			return dockerErr
		}
		if err := libswarm.ValidateStackName(execution.Source.Name); err != nil {
			return common.Classify(common.ErrBadRequest, err)
		}
		report, err := libswarm.PruneStackFileVersions(ctx, docker, execution.Source.Name)
		result.PruneReport = &report
		return err
	case "":
	default:
		return common.Classify(common.ErrBadRequest, errors.New("unsupported Swarm deployment operation"))
	}

	req := execution.Source
	composePath, pathErr := stackComposePath(ctx, "", req.ComposePath)
	if pathErr != nil {
		return pathErr
	}
	dir, dirErr := os.MkdirTemp("", "hivemind-swarm-apply-")
	if dirErr != nil {
		return dirErr
	}
	defer func() { _ = os.RemoveAll(dir) }()
	files := make([]projects.SyncFile, 0, len(req.Files))
	for _, file := range req.Files {
		files = append(files, projects.SyncFile{RelativePath: file.RelativePath, Content: file.Content})
	}
	if _, err := projects.WriteSyncedDirectory(ctx, dir, dir, files); err != nil {
		return err
	}
	workingDir := filepath.Join(dir, filepath.FromSlash(path.Dir(composePath)))
	if err := os.MkdirAll(workingDir, 0o700); err != nil {
		return err
	}
	return s.applyStackToDocker(ctx, environment.LocalEnvironmentID, execution, workingDir, dir)
}

func (s *Service) dispatchStackExecution(ctx context.Context, environmentID string, execution stackExecution) error {
	for i, file := range execution.Source.Files {
		if libswarm.IsEncryptedSourceFile(file.Content, file.RelativePath) {
			content, err := libswarm.DecryptSourceFileWithContext(ctx, file.Content, file.RelativePath)
			if err != nil {
				return common.Classify(common.ErrBadRequest, fmt.Errorf("could not decrypt saved file %q: %w", file.RelativePath, err))
			}
			execution.Source.Files[i].Content = content
		}
	}
	execution.CheckWorkerReplicas = true
	err := s.requestStackExecution(ctx, environmentID, execution, nil)
	replicas := workerReadinessRequest(err)
	if len(replicas) == 0 {
		return stackExecutionError(err)
	}

	agents, err := s.readinessNodeAgents(ctx, environmentID)
	if err != nil {
		return err
	}
	for _, replica := range replicas {
		if healthErr := checkWorkerReplica(ctx, s.environments, agents, replica); healthErr != nil {
			return common.Classify(common.ErrConflict, healthErr)
		}
	}

	// Re-evaluate the exact running tasks on the agent before applying changes.
	execution.VerifiedWorkerReplicas = replicas
	err = s.requestStackExecution(ctx, environmentID, execution, nil)
	if changed := workerReadinessRequest(err); len(changed) > 0 {
		return common.Classify(common.ErrConflict, &dependencyPending{changed[0].Service, "replicas changed during the health check"})
	}
	return stackExecutionError(err)
}

func (s *Service) requestStackExecution(ctx context.Context, environmentID string, execution stackExecution, out *types.ApiResponse[stackExecutionResult]) error {
	payload, err := json.Marshal(execution)
	if err != nil {
		return err
	}
	var output any
	if out != nil {
		output = out
	}
	return s.environments.ProxyJSONRequest(ctx, environmentID, http.MethodPost, "/api/agents/0"+stackExecutionPath, payload, output)
}

func workerReadinessRequest(err error) []readinessReplica {
	status, ok := errors.AsType[*agent.StatusError](err)
	if !ok || status.StatusCode != http.StatusConflict {
		return nil
	}
	var problem struct {
		Type   string `json:"type"`
		Errors []struct {
			Location string             `json:"location"`
			Replicas []readinessReplica `json:"value"`
		} `json:"errors"`
	}
	if json.Unmarshal(status.Body, &problem) != nil || problem.Type != stackWorkerHealthProblem ||
		len(problem.Errors) != 1 || problem.Errors[0].Location != "replicas" {
		return nil
	}
	return problem.Errors[0].Replicas
}

func stackExecutionError(err error) error {
	if transport, ok := errors.AsType[*agent.TransportError](err); ok && transport.Unavailable() {
		return common.NewAPIError("The deployment agent is unavailable. Connect a Swarm manager and try again.",
			common.APIErrorCodeInternalServerError, http.StatusServiceUnavailable)
	}
	status, ok := errors.AsType[*agent.StatusError](err)
	if !ok || status.StatusCode != http.StatusConflict {
		return err
	}
	var problem huma.ErrorModel
	if decodeErr := json.Unmarshal(status.Body, &problem); decodeErr != nil || problem.Detail == "" {
		return err
	}
	if problem.Type != stackDependencyProblem && problem.Type != stackIngressPortProblem {
		return err
	}
	return common.NewAPIError(problem.Detail, common.APIErrorCodeConflict, http.StatusConflict)
}
