package swarm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/swarm"
	dockerclient "github.com/moby/moby/client"

	"kit.getarcane.app"
	"kit.getarcane.app/concurrency"

	"getarcane.dev/types/v3"
)

type (
	resourceRetention map[string][]string

	staleManagedResource struct {
		ID   string
		Name string
	}
)

const (
	// Swarm tears tasks down asynchronously, so a config, secret, or network can
	// stay referenced for a short window after the owning services are removed.
	staleSwarmResourceRemoveAttempts = 5
)

var staleSwarmResourceRemoveBackoff = concurrency.Backoff{Base: 500 * time.Millisecond}

// PruneStackFileVersions removes unreferenced generated configs and secrets.
func PruneStackFileVersions(ctx context.Context, dockerClient *dockerclient.Client, stackName string) (types.SwarmStackPruneReport, error) {
	return cleanupOwnedResources(ctx, dockerClient, types.SwarmStackNamespaceLabel, stackName, nil, nil)
}

func (retention resourceRetention) add(key, reason string) {
	if key != "" && !slices.Contains(retention[key], reason) {
		retention[key] = append(retention[key], reason)
	}
}

func cleanupOwnedResources(
	ctx context.Context,
	dockerClient *dockerclient.Client,
	label, stackName string,
	configMetaByKey map[string]resourceMeta,
	secretMetaByKey map[string]resourceMeta,
) (types.SwarmStackPruneReport, error) {
	report := types.SwarmStackPruneReport{
		Removed: []types.SwarmStackFileVersion{}, Retained: []types.SwarmStackFileVersion{},
	}
	retainedConfigs, retainedSecrets, inventoryErr := referencedStackResources(ctx, dockerClient)
	if inventoryErr != nil {
		return report, inventoryErr
	}
	for _, meta := range configMetaByKey {
		retainedConfigs.add(meta.Name, "desired")
	}
	for _, meta := range secretMetaByKey {
		retainedSecrets.add(meta.Name, "desired")
	}
	if err := cleanupStaleOwnedResources(ctx, label, stackName, retainedConfigs, configFileResourceAdapter(dockerClient), true, true, &report); err != nil {
		return report, err
	}
	err := cleanupStaleOwnedResources(ctx, label, stackName, retainedSecrets, secretFileResourceAdapter(dockerClient), true, true, &report)
	return report, err
}

func referencedStackResources(ctx context.Context, dockerClient *dockerclient.Client) (resourceRetention, resourceRetention, error) {
	services, err := dockerClient.ServiceList(ctx, dockerclient.ServiceListOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list service resource references: %w", err)
	}
	tasks, err := dockerClient.TaskList(ctx, dockerclient.TaskListOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list task resource references: %w", err)
	}
	configs := make(resourceRetention)
	secrets := make(resourceRetention)
	for _, service := range services.Items {
		retainTaskResourceReferences(service.Spec.TaskTemplate, configs, secrets, "service")
		retainTaskResourceReferences(kit.FromPtr(service.PreviousSpec).TaskTemplate, configs, secrets, "rollback")
	}
	for _, task := range tasks.Items {
		retainTaskResourceReferences(task.Spec, configs, secrets, "task")
	}
	return configs, secrets, nil
}

func retainTaskResourceReferences(spec swarm.TaskSpec, configs, secrets resourceRetention, reason string) {
	container := kit.FromPtr(spec.ContainerSpec)
	credentialSpec := kit.FromPtr(kit.FromPtr(container.Privileges).CredentialSpec)
	configs.add(credentialSpec.Config, reason)
	for _, reference := range container.Configs {
		if reference != nil {
			configs.add(reference.ConfigID, reason)
			configs.add(reference.ConfigName, reason)
		}
	}
	for _, reference := range container.Secrets {
		if reference != nil {
			secrets.add(reference.SecretID, reason)
			secrets.add(reference.SecretName, reason)
		}
	}
}

func collectStaleManagedResources[T any](items []T, convert func(T) staleManagedResource) []staleManagedResource {
	resources := make([]staleManagedResource, 0, len(items))
	for _, item := range items {
		resources = append(resources, convert(item))
	}
	return resources
}

func cleanupStaleManagedResources(ctx context.Context, stackName string, retainedResources map[string]struct{}, adapter fileResourceAdapter, managedOnly, tolerateInUse bool) error {
	retention := make(resourceRetention, len(retainedResources))
	for key := range retainedResources {
		retention.add(key, "desired")
	}
	return cleanupStaleOwnedResources(ctx, types.SwarmStackNamespaceLabel, stackName, retention, adapter, managedOnly, tolerateInUse, nil)
}

func cleanupStaleOwnedResources(
	ctx context.Context,
	label, stackName string,
	retainedResources resourceRetention,
	adapter fileResourceAdapter,
	managedOnly bool,
	tolerateInUse bool,
	report *types.SwarmStackPruneReport,
) error {
	resourceTypeLabels := []string{""}
	if managedOnly {
		resourceTypeLabels = []string{resourceTypeLabel, legacyResourceTypeLabel}
	}

	resources := make([]staleManagedResource, 0)
	seenResourceIDs := make(map[string]struct{})
	for _, typeLabel := range resourceTypeLabels {
		filters := make(dockerclient.Filters)
		filters.Add("label", fmt.Sprintf("%s=%s", label, stackName))
		if typeLabel != "" {
			filters.Add("label", typeLabel+"="+adapter.ResourceType)
		}

		listedResources, err := adapter.List(ctx, filters)
		if err != nil {
			return err
		}
		for _, resource := range listedResources {
			if _, seen := seenResourceIDs[resource.ID]; seen {
				continue
			}
			seenResourceIDs[resource.ID] = struct{}{}
			resources = append(resources, resource)
		}
	}

	sort.Slice(resources, func(i, j int) bool { return resources[i].Name < resources[j].Name })
	for _, resource := range resources {
		version := types.SwarmStackFileVersion{Kind: adapter.ResourceType, Name: resource.Name}
		for _, key := range []string{resource.ID, resource.Name} {
			for _, reason := range retainedResources[key] {
				if !slices.Contains(version.Reasons, reason) {
					version.Reasons = append(version.Reasons, reason)
				}
			}
		}
		if len(version.Reasons) > 0 {
			if report != nil {
				report.Retained = append(report.Retained, version)
			}
			continue
		}
		var removalErr error
		if err := removeStaleSwarmResource(ctx, tolerateInUse, func(ctx context.Context) error {
			removalErr = adapter.Remove(ctx, resource.ID)
			return removalErr
		}); err != nil {
			return fmt.Errorf("failed to remove stale stack %s %s: %w", adapter.ResourceType, resource.Name, err)
		}
		if report != nil {
			switch {
			case removalErr == nil:
				report.Removed = append(report.Removed, version)
			case !cerrdefs.IsNotFound(removalErr):
				version.Reasons = []string{"in_use"}
				report.Retained = append(report.Retained, version)
			}
		}
	}

	return nil
}

func removeStaleSwarmResource(ctx context.Context, tolerateInUse bool, remove func(context.Context) error) error {
	attempts := kit.Ternary(tolerateInUse, 1, staleSwarmResourceRemoveAttempts)

	var err error
	for attempt := range attempts {
		err = remove(ctx)
		if err == nil || cerrdefs.IsNotFound(err) {
			return nil
		}
		if !isStaleSwarmResourceStillInUse(err) {
			return err
		}
		if attempt == attempts-1 {
			break
		}
		if sleepErr := staleSwarmResourceRemoveBackoff.Sleep(ctx, attempt); sleepErr != nil {
			return errors.Join(sleepErr, err)
		}
	}

	return kit.Ternary(tolerateInUse, nil, err)
}

func RemoveStackResources(ctx context.Context, dockerClient *dockerclient.Client, stackName string) error {
	return RemoveOwnedResources(ctx, dockerClient, types.SwarmStackNamespaceLabel, stackName)
}

func RemoveOwnedResources(ctx context.Context, dockerClient *dockerclient.Client, label, stackName string) error {
	stackName = strings.TrimSpace(stackName)
	if stackName == "" {
		return invalidStackError(errors.New("stack name is required"))
	}

	if err := cleanupStaleOwnedResources(ctx, label, stackName, nil, configFileResourceAdapter(dockerClient), false, false, nil); err != nil {
		return err
	}
	if err := cleanupStaleOwnedResources(ctx, label, stackName, nil, secretFileResourceAdapter(dockerClient), false, false, nil); err != nil {
		return err
	}

	filters := make(dockerclient.Filters).Add("label", fmt.Sprintf("%s=%s", label, stackName))
	networksResult, err := dockerClient.NetworkList(ctx, dockerclient.NetworkListOptions{Filters: filters})
	if err != nil {
		return fmt.Errorf("failed to list stack networks: %w", err)
	}
	networks := networksResult.Items
	sort.Slice(networks, func(i, j int) bool {
		return networks[i].Name < networks[j].Name
	})
	for _, stackNetwork := range networks {
		if stackNetwork.Ingress {
			continue
		}
		if removeStaleSwarmResourceErr := removeStaleSwarmResource(ctx, false, func(ctx context.Context) error {
			_, networkRemoveErr := dockerClient.NetworkRemove(ctx, stackNetwork.ID, dockerclient.NetworkRemoveOptions{})
			return networkRemoveErr
		}); removeStaleSwarmResourceErr != nil {
			return fmt.Errorf("failed to remove stack network %s: %w", stackNetwork.Name, removeStaleSwarmResourceErr)
		}
	}

	return nil
}

func isStaleSwarmResourceStillInUse(err error) bool {
	if cerrdefs.IsConflict(err) {
		return true
	}

	message := strings.ToLower(err.Error())
	return strings.Contains(message, "in use")
}
