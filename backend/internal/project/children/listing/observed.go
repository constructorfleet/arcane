package listing

import (
	"slices"
	"strings"

	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/container"

	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// ObservedComposeContainers groups ordinary Compose services by their engine-local project name.
func ObservedComposeContainers(containers []container.Summary, known map[string]struct{}) map[string][]container.Summary {
	groups := make(map[string][]container.Summary)
	for _, c := range containers {
		name := docker.ComposeProjectLabel(c.Labels)
		if name == "" || projects.NormalizeProjectName(name) != name ||
			docker.ComposeServiceLabel(c.Labels) == "" || strings.EqualFold(c.Labels[api.OneoffLabel], "true") ||
			c.Labels[types.SwarmStackNamespaceLabel] != "" || c.Labels["com.docker.swarm.service.id"] != "" {
			continue
		}
		if _, saved := known[name]; !saved {
			groups[name] = append(groups[name], c)
		}
	}
	return groups
}

func ObservedRows(snapshot Snapshot, known map[string]struct{}, catalog string) []types.Project {
	groups := ObservedComposeContainers(snapshot.Containers, known)
	rows := make([]types.Project, 0, len(groups))
	for name, members := range groups {
		services := make([]types.ProjectRuntimeService, 0, len(members))
		serviceNames := make(map[string]struct{})
		runningNames := make(map[string]struct{})
		workingDir := members[0].Labels[api.WorkingDirLabel]
		for _, member := range members {
			service := RuntimeServiceFromContainer(catalog, member, projects.ArcaneComposeMetadata{}, snapshot.currentContainerID, snapshot.currentContainerErr)
			services = append(services, service)
			serviceNames[service.Name] = struct{}{}
			if member.State == container.StateRunning {
				runningNames[service.Name] = struct{}{}
			}
			if member.Labels[api.WorkingDirLabel] != workingDir {
				workingDir = ""
			}
		}
		rows = append(rows, types.Project{
			ID:               "compose:" + name,
			Name:             name,
			Path:             workingDir,
			Status:           ProjectStatus(services),
			ServiceCount:     len(serviceNames),
			RunningCount:     len(runningNames),
			RuntimeServices:  services,
			IsDiscovered:     true,
			RedeployDisabled: slices.ContainsFunc(services, func(service types.ProjectRuntimeService) bool { return service.RedeployDisabled }),
		})
	}
	return rows
}
