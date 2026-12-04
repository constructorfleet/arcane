package stacks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/swarm"
	"github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/types/v3"
)

type dependencyPending struct {
	service string
	reason  string
}

func (e *dependencyPending) Error() string {
	return fmt.Sprintf("Waiting for %s: %s", e.service, e.reason)
}

func (s *Service) checkStackDependencies(ctx context.Context, docker *client.Client, environmentID, owner string, dependencies []string) error {
	if len(dependencies) == 0 {
		return nil
	}
	info, err := docker.Info(ctx, client.InfoOptions{})
	if err != nil {
		return err
	}
	localNodeID := info.Info.Swarm.NodeID
	var agents map[string]environment.Environment
	for _, name := range dependencies {
		tasks, taskErr := stackDependencyTasks(ctx, docker, owner, name)
		if taskErr != nil {
			return taskErr
		}
		for _, task := range tasks {
			if task.Status.State != swarm.TaskStateRunning || task.Status.ContainerStatus == nil || task.Status.ContainerStatus.ContainerID == "" {
				return &dependencyPending{name, "waiting for replicas to start"}
			}
			if task.NodeID != localNodeID && agents == nil {
				agents, err = s.readinessNodeAgents(ctx, environmentID)
				if err != nil {
					return err
				}
			}
			if healthErr := checkStackDependencyHealth(ctx, docker, s.environments, localNodeID, name, task, agents); healthErr != nil {
				return healthErr
			}
		}
	}
	return nil
}

func stackDependencyTasks(ctx context.Context, docker *client.Client, owner, name string) ([]swarm.Task, error) {
	services, err := docker.ServiceList(ctx, client.ServiceListOptions{
		Filters: client.Filters{}.Add("name", name),
		Status:  true,
	})
	if err != nil {
		return nil, err
	}
	for _, service := range services.Items {
		if service.Spec.Name != name {
			continue
		}
		if service.Spec.Labels[types.SwarmStackNamespaceLabel] == owner {
			return nil, errors.New("stack readiness dependencies must reference services outside the stack")
		}
		if service.ServiceStatus == nil || service.ServiceStatus.DesiredTasks == 0 {
			return nil, &dependencyPending{name, "service has no desired replicas"}
		}
		tasks, taskErr := docker.TaskList(ctx, client.TaskListOptions{
			Filters: client.Filters{}.Add("service", service.ID).Add("desired-state", "running"),
		})
		if taskErr != nil {
			return nil, taskErr
		}
		if uint64(len(tasks.Items)) < service.ServiceStatus.DesiredTasks {
			return nil, &dependencyPending{name, "waiting for replicas"}
		}
		return tasks.Items, nil
	}
	return nil, &dependencyPending{name, "service is unavailable"}
}

func (s *Service) readinessNodeAgents(ctx context.Context, environmentID string) (map[string]environment.Environment, error) {
	byNode := make(map[string]environment.Environment)
	if s.environments == nil {
		return byNode, nil
	}
	agents, err := s.environments.ListSwarmNodeAgentEnvironments(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	for _, agent := range agents {
		if agent.SwarmNodeID != nil && agent.Enabled {
			byNode[*agent.SwarmNodeID] = agent
		}
	}
	return byNode, nil
}

func checkStackDependencyHealth(
	ctx context.Context, docker *client.Client, environments *environment.EnvironmentService,
	localNodeID, service string, task swarm.Task, agents map[string]environment.Environment,
) error {
	id := task.Status.ContainerStatus.ContainerID
	status := ""
	if task.NodeID == localNodeID {
		result, err := docker.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil && !errdefs.IsNotFound(err) {
			return err
		}
		if state := result.Container.State; state != nil && state.Health != nil {
			status = string(state.Health.Status)
		}
	} else {
		agent, ok := agents[task.NodeID]
		if !ok {
			return &dependencyPending{service, "the replica's node health is unavailable"}
		}
		var result types.ApiResponse[types.ContainerDetails]
		if err := environments.ProxyJSONRequestForEnvironment(ctx, agent, http.MethodGet,
			"/api/agents/0/containers/"+url.PathEscape(id), nil, &result); err != nil {
			return &dependencyPending{service, "the replica's node health is unavailable"}
		}
		if result.Data.State.Health != nil {
			status = result.Data.State.Health.Status
		}
	}
	if !strings.EqualFold(status, "healthy") {
		return &dependencyPending{service, "replicas must pass a container health check"}
	}
	return nil
}
