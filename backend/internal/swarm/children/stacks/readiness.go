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

type (
	dependencyPending struct {
		service string
		reason  string
	}

	readinessReplica struct {
		Service     string `json:"service"`
		NodeID      string `json:"nodeId"`
		ContainerID string `json:"containerId"`
	}

	workerReadinessRequired struct {
		Replicas []readinessReplica
	}
)

func (e *dependencyPending) Error() string {
	return fmt.Sprintf("Waiting for %s: %s", e.service, e.reason)
}

func (e *workerReadinessRequired) Error() string {
	return (&dependencyPending{e.Replicas[0].Service, "worker replica health must be verified"}).Error()
}

func (s *Service) checkStackDependencies(
	ctx context.Context, docker *client.Client, environmentID, owner string, dependencies []string, execution stackExecution,
) error {
	if len(dependencies) == 0 {
		return nil
	}
	info, err := docker.Info(ctx, client.InfoOptions{})
	if err != nil {
		return err
	}
	localNodeID := info.Info.Swarm.NodeID
	var agents map[string]environment.Environment
	var pending []readinessReplica
	verified := make(map[readinessReplica]struct{}, len(execution.VerifiedWorkerReplicas))
	for _, replica := range execution.VerifiedWorkerReplicas {
		verified[replica] = struct{}{}
	}
	for _, name := range dependencies {
		tasks, taskErr := stackDependencyTasks(ctx, docker, owner, name)
		if taskErr != nil {
			return taskErr
		}
		for _, task := range tasks {
			if task.Status.State != swarm.TaskStateRunning || task.Status.ContainerStatus == nil || task.Status.ContainerStatus.ContainerID == "" {
				return &dependencyPending{name, "waiting for replicas to start"}
			}
			if task.NodeID != localNodeID && execution.CheckWorkerReplicas {
				replica := readinessReplica{name, task.NodeID, task.Status.ContainerStatus.ContainerID}
				if _, ok := verified[replica]; !ok {
					pending = append(pending, replica)
				}
				continue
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
	if len(pending) > 0 {
		return &workerReadinessRequired{Replicas: pending}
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
		return checkWorkerReplica(ctx, environments, agents, readinessReplica{service, task.NodeID, id})
	}
	if !strings.EqualFold(status, "healthy") {
		return &dependencyPending{service, "replicas must pass a container health check"}
	}
	return nil
}

func checkWorkerReplica(
	ctx context.Context, environments *environment.EnvironmentService, agents map[string]environment.Environment, replica readinessReplica,
) error {
	agent, ok := agents[replica.NodeID]
	if !ok {
		return &dependencyPending{replica.Service, "the replica's node health is unavailable"}
	}
	var result types.ApiResponse[types.ContainerDetails]
	if err := environments.ProxyJSONRequestForEnvironment(ctx, agent, http.MethodGet,
		"/api/agents/0/containers/"+url.PathEscape(replica.ContainerID), nil, &result); err != nil {
		return &dependencyPending{replica.Service, "the replica's node health is unavailable"}
	}
	if result.Data.State.Health == nil || !strings.EqualFold(result.Data.State.Health.Status, "healthy") {
		return &dependencyPending{replica.Service, "replicas must pass a container health check"}
	}
	return nil
}
