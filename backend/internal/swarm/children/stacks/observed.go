package stacks

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/swarm"
	"github.com/moby/moby/client"
	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/agent"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type observedComposeOptions struct {
	StackName      string
	ServiceID      string
	AdoptConfigs   bool
	RecoverConfigs bool
}

func (s *Service) readObservedCompose(ctx context.Context, environmentID string, options observedComposeOptions) (*types.SwarmObservedCompose, error) {
	if _, remote := ctx.Value(clusterSourceScopeKey{}).(string); !remote {
		return s.ObservedCompose(ctx, options)
	}
	query := url.Values{
		"recoverConfigs": {strconv.FormatBool(options.RecoverConfigs)},
		"adoptConfigs":   {strconv.FormatBool(options.AdoptConfigs)},
		"serviceId":      {options.ServiceID},
		"serviceSource":  {strconv.FormatBool(options.ServiceID != "")},
	}
	endpoint := "/api/agents/0/swarm/stacks/" + url.PathEscape(options.StackName) + "/observed-compose?" + query.Encode()
	var response types.ApiResponse[types.SwarmObservedCompose]
	err := s.environments.ProxyJSONRequest(ctx, environmentID, http.MethodGet, endpoint, nil, &response)
	if status, ok := errors.AsType[*agent.StatusError](err); ok && status.StatusCode == http.StatusNotFound {
		return nil, errdefs.ErrNotFound
	}
	return &response.Data, err
}

func (s *Service) ObservedCompose(ctx context.Context, options observedComposeOptions) (*types.SwarmObservedCompose, error) {
	name, serviceID := options.StackName, options.ServiceID
	if err := s.ensureManager(ctx); err != nil {
		return nil, err
	}
	var services []swarm.Service
	var err error
	if serviceID == "" {
		services, err = s.listStackServicesRaw(ctx, name)
		if err != nil {
			return nil, err
		}
	} else {
		inspected, inspectErr := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ServiceInspectResult, error) {
			return dockerClient.ServiceInspect(ctx, serviceID, client.ServiceInspectOptions{})
		})
		if inspectErr != nil {
			return nil, inspectErr
		}
		service := inspected.Service
		if service.ID != serviceID || service.Spec.Name != name || service.Spec.Labels[types.SwarmStackNamespaceLabel] != "" {
			return nil, errdefs.ErrNotFound
		}
		if nameErr := libswarm.ValidateStackName(name); nameErr != nil {
			return nil, fmt.Errorf("%w: %w", errdefs.ErrInvalidArgument, nameErr)
		}
		if service.Spec.TaskTemplate.ContainerSpec == nil {
			return nil, fmt.Errorf("only container-backed services can be onboarded as Compose: %w", errdefs.ErrInvalidArgument)
		}
		services = []swarm.Service{service}
	}
	if len(services) == 0 {
		return nil, errdefs.ErrNotFound
	}
	var ownedConfigs map[string]types.SwarmSyncFile
	if options.RecoverConfigs || (options.AdoptConfigs && serviceID == "") {
		ownedConfigs, err = s.observeOwnedConfigs(ctx, name, services, options.RecoverConfigs)
		if err != nil {
			return nil, err
		}
	}
	networkNames, err := s.observedNetworkNames(ctx, services)
	if err != nil {
		return nil, err
	}
	project := projectObservedServices(name, services, ownedConfigs, networkNames, options.RecoverConfigs)
	if serviceID != "" {
		project["x-hivemind"] = map[string]string{"adopted-service": serviceID}
	}
	content, err := yaml.Marshal(project)
	if err != nil {
		return nil, err
	}
	return &types.SwarmObservedCompose{ComposeContent: string(content), OwnedConfigs: ownedConfigs}, nil
}

func (s *Service) observedNetworkNames(ctx context.Context, services []swarm.Service) (map[string]string, error) {
	names := make(map[string]string)
	for _, service := range services {
		for _, attachment := range service.Spec.TaskTemplate.Networks {
			names[attachment.Target] = ""
		}
	}
	if len(names) == 0 {
		return names, nil
	}
	networks, err := s.docker.Call(ctx, func(ctx context.Context, cli *client.Client) (client.NetworkListResult, error) {
		return cli.NetworkList(ctx, client.NetworkListOptions{})
	})
	if err != nil {
		return nil, fmt.Errorf("read Docker networks for observed Compose: %w", err)
	}
	counts := make(map[string]int, len(networks.Items))
	for _, network := range networks.Items {
		counts[network.Name]++
		if _, referenced := names[network.ID]; referenced {
			names[network.ID] = network.Name
		}
	}
	for _, target := range slices.Sorted(maps.Keys(names)) {
		name := names[target]
		if name == "" && counts[target] > 0 {
			name = target
		}
		if name == "" {
			return nil, common.Classify(common.ErrConflict, fmt.Errorf("network %q referenced by the running stack could not be found", target))
		}
		if counts[name] != 1 {
			return nil, common.Classify(common.ErrConflict, fmt.Errorf("network name %q is ambiguous in Docker", name))
		}
		names[target] = name
	}
	return names, nil
}

func projectObservedServices(namespace string, services []swarm.Service, ownedConfigs map[string]types.SwarmSyncFile, networkNames map[string]string, recoverConfigs bool) map[string]any {
	observed := make(map[string]any, len(services))
	secrets := map[string]any{}
	configs := map[string]any{}
	networks := map[string]any{}
	volumes := map[string]any{}
	for _, service := range services {
		spec := service.Spec
		container := spec.TaskTemplate.ContainerSpec
		if container == nil {
			continue
		}
		entry := observedContainer(spec, networks, volumes, networkNames)
		if deploy := observedDeployment(spec); len(deploy) > 0 {
			entry["deploy"] = deploy
		}
		if len(container.Secrets) > 0 {
			references := make([]map[string]string, 0, len(container.Secrets))
			for _, secret := range container.Secrets {
				if secret == nil || secret.File == nil {
					continue
				}
				secrets[secret.SecretName] = map[string]bool{"external": true}
				references = append(references, map[string]string{"source": secret.SecretName, "target": secret.File.Name})
			}
			if len(references) > 0 {
				entry["secrets"] = references
			}
		}
		if references := observedConfigReferences(container.Configs, configs, ownedConfigs, recoverConfigs); len(references) > 0 {
			entry["configs"] = references
		}
		observed[strings.TrimPrefix(spec.Name, namespace+"_")] = entry
	}
	result := map[string]any{"services": observed}
	if len(networks) > 0 {
		result["networks"] = networks
	}
	if len(volumes) > 0 {
		result["volumes"] = volumes
	}
	if len(secrets) > 0 {
		result["secrets"] = secrets
	}
	if len(configs) > 0 {
		result["configs"] = configs
	}
	return result
}

func observedConfigReferences(
	references []*swarm.ConfigReference,
	configs map[string]any,
	ownedConfigs map[string]types.SwarmSyncFile,
	recoverConfigs bool,
) []map[string]any {
	result := make([]map[string]any, 0, len(references))
	for _, config := range references {
		if config == nil || config.File == nil {
			continue
		}
		if file, owned := ownedConfigs[config.ConfigName]; owned {
			definition := map[string]string{"file": "../" + file.RelativePath}
			if !recoverConfigs {
				definition["name"] = config.ConfigName
			}
			configs[config.ConfigName] = definition
		} else {
			configs[config.ConfigName] = map[string]bool{"external": true}
		}
		reference := map[string]any{"source": config.ConfigName, "target": config.File.Name, "mode": uint32(config.File.Mode)}
		if config.File.UID != "" {
			reference["uid"] = config.File.UID
		}
		if config.File.GID != "" {
			reference["gid"] = config.File.GID
		}
		result = append(result, reference)
	}
	return result
}

func (s *Service) observeOwnedConfigs(ctx context.Context, stackName string, services []swarm.Service, recoverConfigs bool) (map[string]types.SwarmSyncFile, error) {
	candidates := make(map[string]string)
	for _, service := range services {
		container := service.Spec.TaskTemplate.ContainerSpec
		if container == nil {
			continue
		}
		for _, reference := range container.Configs {
			if reference != nil && reference.File != nil && reference.ConfigID != "" {
				candidates[reference.ConfigID] = reference.ConfigName
			}
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	if !recoverConfigs {
		result, err := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ServiceListResult, error) {
			return dockerClient.ServiceList(ctx, client.ServiceListOptions{})
		})
		if err != nil {
			return nil, fmt.Errorf("verify shared config consumers: %w", err)
		}
		for id := range sharedObservedConfigIDs(stackName, result.Items) {
			delete(candidates, id)
		}
	}

	files := make(map[string]types.SwarmSyncFile, len(candidates))
	for _, id := range slices.Sorted(maps.Keys(candidates)) {
		name := candidates[id]
		if name == "" || name == "." || name == ".." || path.Base(name) != name || strings.ContainsAny(name, "\\$") {
			continue
		}
		inspected, inspectErr := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ConfigInspectResult, error) {
			return dockerClient.ConfigInspect(ctx, id, client.ConfigInspectOptions{})
		})
		if errdefs.IsNotFound(inspectErr) {
			continue
		}
		if inspectErr != nil {
			return nil, fmt.Errorf("read observed config %q: %w", name, inspectErr)
		}
		config := inspected.Config
		if config.ID == id && config.Spec.Name == name && (recoverConfigs || config.Spec.Labels[types.SwarmStackNamespaceLabel] == stackName) &&
			config.Spec.Templating == nil {
			files[name] = types.SwarmSyncFile{RelativePath: path.Join("files", name), Content: append([]byte{}, config.Spec.Data...)}
		}
	}
	return files, nil
}

func sharedObservedConfigIDs(stackName string, services []swarm.Service) map[string]struct{} {
	shared := make(map[string]struct{})
	for _, service := range services {
		container := service.Spec.TaskTemplate.ContainerSpec
		if container == nil || service.Spec.Labels[types.SwarmStackNamespaceLabel] == stackName {
			continue
		}
		for _, reference := range container.Configs {
			if reference != nil && reference.ConfigID != "" {
				shared[reference.ConfigID] = struct{}{}
			}
		}
	}
	return shared
}

func observedDeployment(spec swarm.ServiceSpec) map[string]any {
	deploy := map[string]any{}
	if labels := observedLabels(spec.Labels); len(labels) > 0 {
		deploy["labels"] = labels
	}
	if endpoint := spec.EndpointSpec; endpoint != nil && endpoint.Mode != "" {
		deploy["endpoint_mode"] = endpoint.Mode
	}
	switch {
	case spec.Mode.Global != nil:
		deploy["mode"] = "global"
	case spec.Mode.Replicated != nil:
		deploy["mode"] = "replicated"
		if spec.Mode.Replicated.Replicas != nil {
			deploy["replicas"] = *spec.Mode.Replicated.Replicas
		}
	case spec.Mode.GlobalJob != nil:
		deploy["mode"] = "global-job"
	case spec.Mode.ReplicatedJob != nil:
		deploy["mode"] = "replicated-job"
	}
	if p := spec.TaskTemplate.Placement; p != nil {
		placement := map[string]any{}
		if len(p.Constraints) > 0 {
			placement["constraints"] = p.Constraints
		}
		if p.MaxReplicas > 0 {
			placement["max_replicas_per_node"] = p.MaxReplicas
		}
		for _, preference := range p.Preferences {
			if preference.Spread != nil {
				existing, _ := placement["preferences"].([]map[string]string)
				placement["preferences"] = append(existing, map[string]string{"spread": preference.Spread.SpreadDescriptor})
			}
		}
		if len(placement) > 0 {
			deploy["placement"] = placement
		}
	}
	return deploy
}

func observedContainer(spec swarm.ServiceSpec, networks, volumes map[string]any, networkNames map[string]string) map[string]any {
	container := spec.TaskTemplate.ContainerSpec
	entry := map[string]any{"image": container.Image}
	for key, value := range map[string]string{
		"working_dir": container.Dir, "user": container.User, "hostname": container.Hostname,
		"stop_signal": container.StopSignal, "runtime": string(spec.TaskTemplate.Runtime),
	} {
		if value != "" {
			entry[key] = value
		}
	}
	for key, value := range map[string][]string{
		"entrypoint": container.Command, "command": container.Args, "environment": container.Env,
		"group_add": container.Groups, "cap_add": container.CapabilityAdd, "cap_drop": container.CapabilityDrop,
	} {
		if len(value) > 0 {
			escaped := slices.Clone(value)
			for index := range escaped {
				escaped[index] = strings.ReplaceAll(escaped[index], "$", "$$")
			}
			entry[key] = escaped
		}
	}
	for key, value := range map[string]bool{"read_only": container.ReadOnly, "tty": container.TTY, "stdin_open": container.OpenStdin} {
		if value {
			entry[key] = value
		}
	}
	if container.Init != nil {
		entry["init"] = *container.Init
	}
	if container.StopGracePeriod != nil {
		entry["stop_grace_period"] = container.StopGracePeriod.String()
	}
	if labels := observedLabels(container.Labels); len(labels) > 0 {
		entry["labels"] = labels
	}
	if len(container.Mounts) > 0 {
		mounts := make([]map[string]any, 0, len(container.Mounts))
		for _, m := range container.Mounts {
			item := map[string]any{"type": string(m.Type), "target": m.Target}
			if m.Source != "" {
				item["source"] = m.Source
				if m.Type == "volume" {
					volumes[m.Source] = map[string]bool{"external": true}
				}
			}
			if m.ReadOnly {
				item["read_only"] = true
			}
			mounts = append(mounts, item)
		}
		entry["volumes"] = mounts
	}
	if len(spec.TaskTemplate.Networks) > 0 {
		attachments := map[string]any{}
		for _, network := range spec.TaskTemplate.Networks {
			name := networkNames[network.Target]
			networks[name] = map[string]any{"external": true, "name": name}
			attachments[name] = map[string]any{"aliases": network.Aliases}
		}
		entry["networks"] = attachments
	}
	if endpoint := spec.EndpointSpec; endpoint != nil && len(endpoint.Ports) > 0 {
		ports := make([]map[string]any, 0, len(endpoint.Ports))
		for _, port := range endpoint.Ports {
			item := map[string]any{"target": port.TargetPort, "protocol": port.Protocol, "mode": port.PublishMode}
			if port.PublishedPort > 0 {
				item["published"] = strconv.FormatUint(uint64(port.PublishedPort), 10)
			}
			ports = append(ports, item)
		}
		entry["ports"] = ports
	}
	return entry
}

func observedLabels(labels map[string]string) map[string]string {
	result := maps.Clone(labels)
	delete(result, types.SwarmStackNamespaceLabel)
	delete(result, "com.docker.stack.image")
	for key, value := range result {
		result[key] = strings.ReplaceAll(value, "$", "$$")
	}
	return result
}
