package projects

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	composetypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
)

type observedNetwork struct {
	IPAM    *network.EndpointIPAMConfig
	Aliases []string
}

func groupObservedContainers(inspected []container.InspectResponse) (map[string][]container.InspectResponse, error) {
	groups := make(map[string][]container.InspectResponse)
	seen := make(map[string]bool, len(inspected))
	for _, item := range inspected {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		if item.Config == nil || item.HostConfig == nil {
			return nil, fmt.Errorf("configuration for container %q is unavailable: %w", item.Name, errdefs.ErrInvalidArgument)
		}
		key := cmp.Or(item.Config.Labels[api.ServiceLabel], strings.TrimPrefix(item.Name, "/"))
		groups[key] = append(groups[key], item)
	}
	for key, group := range groups {
		slices.SortFunc(group, func(a, b container.InspectResponse) int { return cmp.Compare(a.Name, b.Name) })
		for _, member := range group[1:] {
			if !sameObservedReplicaSettings(group[0], member) {
				return nil, fmt.Errorf("replicas of Compose service %q have different settings; import the original Compose source: %w", key, errdefs.ErrInvalidArgument)
			}
		}
	}
	return groups, nil
}

func sameObservedReplicaSettings(a, b container.InspectResponse) bool {
	return a.Image == b.Image &&
		reflect.DeepEqual(observedReplicaConfig(a), observedReplicaConfig(b)) &&
		reflect.DeepEqual(a.HostConfig, b.HostConfig) &&
		reflect.DeepEqual(observedReplicaMounts(a), observedReplicaMounts(b)) &&
		reflect.DeepEqual(observedReplicaNetworks(a), observedReplicaNetworks(b))
}

func observedReplicaConfig(item container.InspectResponse) container.Config {
	config := *item.Config
	config.Labels = maps.Clone(config.Labels)
	delete(config.Labels, api.ContainerNumberLabel)
	if config.Hostname == item.ID[:min(12, len(item.ID))] || config.Hostname == strings.TrimPrefix(item.Name, "/") {
		config.Hostname = ""
	}
	return config
}

func observedReplicaMounts(item container.InspectResponse) []container.MountPoint {
	mounts := slices.Clone(item.Mounts)
	slices.SortFunc(mounts, func(a, b container.MountPoint) int { return cmp.Compare(a.Destination, b.Destination) })
	return mounts
}

func observedReplicaNetworks(item container.InspectResponse) map[string]observedNetwork {
	result := make(map[string]observedNetwork)
	if item.NetworkSettings != nil {
		for name, endpoint := range item.NetworkSettings.Networks {
			if endpoint != nil {
				result[name] = observedNetwork{
					Aliases: observedReplicaAliases(item, endpoint.Aliases),
					IPAM:    endpoint.IPAMConfig,
				}
			}
		}
	}
	return result
}

func observedReplicaAliases(item container.InspectResponse, aliases []string) []string {
	name := strings.TrimPrefix(item.Name, "/")
	shared := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		if alias != name && alias != item.ID && alias != item.ID[:min(12, len(item.ID))] {
			shared = append(shared, alias)
		}
	}
	slices.Sort(shared)
	return slices.Compact(shared)
}

func applyObservedContainerGroups(model *composetypes.Project, groups map[string][]container.InspectResponse) error {
	adopted := make(map[string][]string, len(groups))
	for key, group := range groups {
		first := group[0]
		service, ok := model.Services[key]
		if !ok {
			return fmt.Errorf("unable to project container %q into Compose", first.Name)
		}
		applyObservedContainerConfig(&service, first)
		service.Scale = new(len(group))
		if len(group) > 1 {
			service.ContainerName = ""
			service.Hostname = observedReplicaConfig(first).Hostname
			for _, network := range service.Networks {
				network.Aliases = observedReplicaAliases(first, network.Aliases)
			}
		}
		model.Services[key] = service
		for _, member := range group {
			adopted[key] = append(adopted[key], member.ID)
		}
	}
	model.Extensions = composetypes.Extensions{"x-hivemind": map[string]any{"adopted-containers": adopted}}
	return nil
}
