package stacks

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/containerd/errdefs"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

const (
	stackDeploymentPrefix = "swarm-stack-deploy:"
	stackActivationPrefix = "swarm-stack-active:"
	stackResultPrefix     = "swarm-stack-deploy-result:"
)

func stackDeploymentKey(environmentID, name string) string {
	return stackDeploymentPrefix + projects.SanitizeProjectName(environmentID) + ":" + projects.SanitizeProjectName(name)
}

func stackActivationKey(environmentID, name string) string {
	return stackActivationPrefix + projects.SanitizeProjectName(environmentID) + ":" + projects.SanitizeProjectName(name)
}

func (s *Service) stackDeploymentActive(ctx context.Context, environmentID, name string) (bool, error) {
	value, found, err := s.kv.Get(ctx, stackActivationKey(sourceScopeID(ctx, environmentID), name))
	if err != nil || found {
		return value == "true", err
	}
	// Sources deployed before the activation record existed remain eligible.
	if _, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote {
		_, observedErr := s.readObservedCompose(ctx, environmentID, observedComposeOptions{StackName: name})
		if errdefs.IsNotFound(observedErr) {
			return false, nil
		}
		return observedErr == nil, observedErr
	}
	services, err := s.listStackServicesRaw(ctx, name)
	return len(services) != 0, err
}

func (s *Service) ContinuousDeployment(ctx context.Context, environmentID, name string) (types.SwarmStackContinuousDeployment, error) {
	policy := types.SwarmStackContinuousDeployment{IntervalMinutes: 1, ResolveImage: "always"}
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return policy, scopeErr
	}
	value, found, err := s.kv.Get(ctx, stackDeploymentKey(sourceScopeID(ctx, environmentID), name))
	if err == nil && value != "" {
		err = json.Unmarshal([]byte(value), &policy)
	}
	policy.Configured = found
	return policy, err
}

func (s *Service) ContinuousDeploymentRules(ctx context.Context, environmentID string) ([]types.SwarmStackDeploymentRule, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	scope := projects.SanitizeProjectName(sourceScopeID(ctx, environmentID))
	prefix := stackDeploymentPrefix + scope + ":"
	entries, err := s.kv.ListByPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}
	rules := make([]types.SwarmStackDeploymentRule, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimPrefix(entry.Key, prefix)
		rule := types.SwarmStackDeploymentRule{StackName: name}
		if decodeErr := json.Unmarshal([]byte(entry.Value), &rule.SwarmStackContinuousDeployment); decodeErr != nil {
			return nil, decodeErr
		}
		rule.Configured = true
		resultKey := stackResultPrefix + scope + ":" + name
		value, found, resultErr := s.kv.Get(ctx, resultKey)
		if resultErr != nil {
			return nil, resultErr
		}
		if found {
			if decodeErr := json.Unmarshal([]byte(value), &rule.LastRun); decodeErr != nil {
				return nil, decodeErr
			}
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func (s *Service) RemoveContinuousDeployment(ctx context.Context, environmentID, name string) error {
	if name == "" || projects.SanitizeProjectName(name) != name {
		return common.Classify(common.ErrBadRequest, errors.New("select a valid stack on its Swarm manager"))
	}
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return scopeErr
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	scope := sourceScopeID(ctx, environmentID)
	key := stackDeploymentKey(scope, name)
	if err := s.kv.Delete(ctx, key); err != nil {
		return err
	}
	s.scheduler.RemoveJob(ctx, key)
	return s.kv.Delete(ctx, stackResultPrefix+scope+":"+name)
}

func (s *Service) SetContinuousDeployment(ctx context.Context, environmentID, name string, policy types.SwarmStackContinuousDeployment) error {
	if policy.Enabled && s.settingsService.GetBoolSetting(ctx, "manualStackRelease") {
		return common.Classify(common.ErrForbidden, errors.New("continuous deployments are disabled for this release"))
	}
	if strings.TrimSpace(name) != name || projects.SanitizeProjectName(name) != name {
		return common.Classify(common.ErrBadRequest, errors.New("invalid stack name"))
	}
	if policy.IntervalMinutes < 1 || policy.IntervalMinutes > 1440 {
		return common.Classify(common.ErrBadRequest, errors.New("deployment interval must be between 1 and 1440 minutes"))
	}
	if policy.ResolveImage != "always" && policy.ResolveImage != "changed" {
		return common.Classify(common.ErrBadRequest, errors.New("select always or changed for image resolution"))
	}
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return scopeErr
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err != nil {
		return err
	}
	if refreshErr := store.refresh(ctx); refreshErr != nil {
		return refreshErr
	}
	if _, sourceErr := s.GetStackSource(ctx, environmentID, name); sourceErr != nil {
		return sourceErr
	}
	scope := sourceScopeID(ctx, environmentID)
	key := stackDeploymentKey(scope, name)
	if saveErr := s.saveContinuousDeployment(ctx, key, policy); saveErr != nil {
		return saveErr
	}
	return s.registerContinuousDeployment(ctx, scope, name, policy)
}

func (s *Service) saveContinuousDeployment(ctx context.Context, key string, policy types.SwarmStackContinuousDeployment) error {
	data, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	return s.kv.Set(ctx, key, string(data))
}

func (s *Service) RegisterContinuousDeployments(ctx context.Context) error {
	entries, err := s.kv.ListByPrefix(ctx, stackDeploymentPrefix)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		var policy types.SwarmStackContinuousDeployment
		if parseErr := json.Unmarshal([]byte(entry.Value), &policy); parseErr != nil {
			return parseErr
		}
		scope, name, found := strings.Cut(strings.TrimPrefix(entry.Key, stackDeploymentPrefix), ":")
		if found && policy.Enabled {
			if registerErr := s.registerContinuousDeployment(ctx, scope, name, policy); registerErr != nil {
				return registerErr
			}
		}
	}
	return nil
}

func (s *Service) registerContinuousDeployment(ctx context.Context, scope, name string, policy types.SwarmStackContinuousDeployment) error {
	key := stackDeploymentKey(scope, name)
	if !policy.Enabled {
		s.scheduler.RemoveJob(ctx, key)
		return nil
	}
	job := &types.GenericJob{
		JobName: key,
		ScheduleFn: func(context.Context) string {
			return fmt.Sprintf("@every %dm", policy.IntervalMinutes)
		},
		RunFn: func(ctx context.Context) (types.SchedulerOutcome, error) {
			return s.runContinuousDeployment(ctx, scope, name)
		},
	}
	return s.scheduler.AddJob(ctx, job)
}

func (s *Service) runContinuousDeployment(ctx context.Context, scope, name string) (outcome types.SchedulerOutcome, runErr error) {
	if s.settingsService.GetBoolSetting(ctx, "manualStackRelease") {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped, Message: "Continuous deployments are disabled for this release"}, nil
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	environmentID := scope
	if s.findExecutor != nil {
		var err error
		environmentID, err = s.findExecutor(ctx, scope)
		if err != nil {
			return types.SchedulerOutcome{}, err
		}
		ctx = context.WithValue(ctx, clusterSourceScopeKey{}, scope)
	}
	policy, err := s.ContinuousDeployment(ctx, environmentID, name)
	if err != nil {
		return types.SchedulerOutcome{}, err
	}
	if !policy.Enabled {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped}, nil
	}
	defer func() {
		status := outcome.Status
		if runErr != nil {
			status = types.RunStatusFailed
		}
		result := types.SwarmStackDeploymentResult{CompletedAt: time.Now().UTC(), Status: status}
		data, saveErr := json.Marshal(result)
		if saveErr == nil {
			saveErr = s.kv.Set(context.WithoutCancel(ctx), stackResultPrefix+scope+":"+name, string(data))
		}
		if saveErr != nil {
			slog.WarnContext(ctx, "Could not save scheduled stack deployment result", "stack", name, "error", saveErr)
		}
	}()
	active, err := s.stackDeploymentActive(ctx, environmentID, name)
	if err != nil {
		return types.SchedulerOutcome{}, err
	}
	if !active {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped, Message: "The stack is stopped or has not been deployed"}, nil
	}

	store, err := s.sourceStore(ctx, environmentID)
	if err == nil {
		err = store.refresh(ctx)
	}
	if err == nil {
		err = s.deploySavedStack(ctx, environmentID, name, policy.ResolveImage)
	}
	var pending *dependencyPending
	if errors.As(err, &pending) {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped, Message: pending.Error()}, nil
	}
	if errdefs.IsNotFound(err) {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped, Message: "The saved stack bundle is missing"}, nil
	}
	if err != nil {
		slog.WarnContext(ctx, "Scheduled stack deployment failed", "stack", name, "error", err)
		return types.SchedulerOutcome{}, err
	}
	message := "Applied the saved stack bundle"
	if revision, revisionErr := store.deployRevision(); revisionErr == nil && revision != "" {
		message += " at " + revision
	}
	return types.SchedulerOutcome{Status: types.RunStatusSucceeded, Message: message}, nil
}

// Pruning is optional and shares the deployment lock with manual and timed runs.
func (s *Service) pruneFileVersions(ctx context.Context, environmentID, name string) (types.SwarmStackPruneReport, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return types.SwarmStackPruneReport{}, scopeErr
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	if _, sourceErr := s.GetStackSource(ctx, environmentID, name); sourceErr != nil {
		return types.SwarmStackPruneReport{}, sourceErr
	}
	if clusterID, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote {
		var response types.ApiResponse[stackExecutionResult]
		if err := s.requestStackExecution(ctx, environmentID, stackExecution{
			Operation: "prune", ClusterID: clusterID, Source: types.SwarmStackDeployRequest{Name: name},
		}, &response); err != nil {
			return types.SwarmStackPruneReport{}, stackExecutionError(err)
		}
		if response.Data.PruneReport == nil {
			return types.SwarmStackPruneReport{}, common.Classify(common.ErrUnavailable, errors.New("the deployment agent did not return a prune report"))
		}
		return *response.Data.PruneReport, nil
	}
	if err := s.ensureManager(ctx); err != nil {
		return types.SwarmStackPruneReport{}, err
	}

	docker, err := s.docker.GetClient(ctx)
	if err != nil {
		return types.SwarmStackPruneReport{}, err
	}
	return libswarm.PruneStackFileVersions(ctx, docker, name)
}
