package stacks

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/containerd/errdefs"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

const (
	stackDeploymentPrefix = "swarm-stack-deploy:"
	stackActivationPrefix = "swarm-stack-active:"
)

func stackDeploymentKey(environmentID, name string) string {
	return stackDeploymentPrefix + projects.SanitizeProjectName(environmentID) + ":" + projects.SanitizeProjectName(name)
}

func stackActivationKey(environmentID, name string) string {
	return stackActivationPrefix + projects.SanitizeProjectName(environmentID) + ":" + projects.SanitizeProjectName(name)
}

func (s *Service) stackDeploymentActive(ctx context.Context, name string) (bool, error) {
	value, found, err := s.kv.Get(ctx, stackActivationKey("0", name))
	if err != nil || found {
		return value == "true", err
	}
	// Sources deployed before the activation record existed remain eligible.
	services, err := s.listStackServicesRaw(ctx, name)
	return len(services) != 0, err
}

func (s *Service) ContinuousDeployment(ctx context.Context, environmentID, name string) (types.SwarmStackContinuousDeployment, error) {
	value, _, err := s.kv.Get(ctx, stackDeploymentKey(environmentID, name))
	policy := types.SwarmStackContinuousDeployment{IntervalMinutes: 1, ResolveImage: "always"}
	if err == nil && value != "" {
		err = json.Unmarshal([]byte(value), &policy)
	}
	return policy, err
}

func (s *Service) SetContinuousDeployment(ctx context.Context, environmentID, name string, policy types.SwarmStackContinuousDeployment) error {
	if policy.Enabled && s.settingsService.GetBoolSetting(ctx, "manualStackRelease") {
		return common.Classify(common.ErrForbidden, errors.New("continuous deployments are disabled for this release"))
	}
	if environmentID != "0" {
		return common.Classify(common.ErrBadRequest, errors.New("continuous deployment must be configured on the manager that owns this Swarm"))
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
	key := stackDeploymentKey(environmentID, name)
	if saveErr := s.saveContinuousDeployment(ctx, key, policy); saveErr != nil {
		return saveErr
	}
	return s.registerContinuousDeployment(ctx, name, policy)
}

func (s *Service) saveContinuousDeployment(ctx context.Context, key string, policy types.SwarmStackContinuousDeployment) error {
	data, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	return s.kv.Set(ctx, key, string(data))
}

func (s *Service) RegisterContinuousDeployments(ctx context.Context) error {
	const localPrefix = stackDeploymentPrefix + "0:"
	entries, err := s.kv.ListByPrefix(ctx, localPrefix)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		var policy types.SwarmStackContinuousDeployment
		if parseErr := json.Unmarshal([]byte(entry.Value), &policy); parseErr != nil {
			return parseErr
		}
		if policy.Enabled {
			if registerErr := s.registerContinuousDeployment(ctx, entry.Key[len(localPrefix):], policy); registerErr != nil {
				return registerErr
			}
		}
	}
	return nil
}

func (s *Service) registerContinuousDeployment(ctx context.Context, name string, policy types.SwarmStackContinuousDeployment) error {
	key := stackDeploymentKey("0", name)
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
			return s.runContinuousDeployment(ctx, name)
		},
	}
	return s.scheduler.AddJob(ctx, job)
}

func (s *Service) runContinuousDeployment(ctx context.Context, name string) (types.SchedulerOutcome, error) {
	if s.settingsService.GetBoolSetting(ctx, "manualStackRelease") {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped, Message: "Continuous deployments are disabled for this release"}, nil
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	policy, err := s.ContinuousDeployment(ctx, "0", name)
	if err != nil {
		return types.SchedulerOutcome{}, err
	}
	if !policy.Enabled {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped}, nil
	}
	active, err := s.stackDeploymentActive(ctx, name)
	if err != nil {
		return types.SchedulerOutcome{}, err
	}
	if !active {
		return types.SchedulerOutcome{Status: types.RunStatusSkipped, Message: "The stack is stopped or has not been deployed"}, nil
	}

	store, err := s.sourceStore(ctx, "0")
	if err == nil {
		err = store.refresh(ctx)
	}
	if err == nil {
		err = s.deploySavedStack(ctx, "0", name, policy.ResolveImage)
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
func (s *Service) pruneFileVersions(ctx context.Context, environmentID, name string) error {
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	if err := s.ensureManager(ctx); err != nil {
		return err
	}
	if _, sourceErr := s.GetStackSource(ctx, environmentID, name); sourceErr != nil {
		return sourceErr
	}
	docker, err := s.docker.GetClient(ctx)
	if err != nil {
		return err
	}
	return libswarm.PruneStackFileVersions(ctx, docker, name)
}
