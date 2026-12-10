package swarm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	composegotypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/moby/moby/api/types/swarm"
	dockerclient "github.com/moby/moby/client"

	"kit.getarcane.app"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	StackDeployOptions struct {
		CheckDependencies    func(context.Context, []string) error
		RegistryAuthForImage func(context.Context, string) (string, error)
		PathMapper           *projects.PathMapper
		Name                 string
		ComposeContent       string
		OverrideContent      string
		EnvContent           string
		ResolveImage         string
		WorkingDir           string
		BundleRoot           string
		SharedVariables      []types.EnvVariable
		WithRegistryAuth     bool
		Prune                bool
		AllowServiceAdoption bool
		IndependentService   bool
	}
)

func DeployStack(ctx context.Context, dockerClient *dockerclient.Client, opts StackDeployOptions) error {
	stackName := strings.TrimSpace(opts.Name)
	if err := ValidateStackName(stackName); err != nil {
		return invalidStackError(err)
	}
	ns := namespace{name: stackName}
	ownerLabel := types.SwarmStackNamespaceLabel
	if opts.IndependentService {
		ns.name = "hivemind.service." + stackName
		ownerLabel = types.SwarmServiceSourceLabel
	}
	resolveMode, err := normalizeResolveImageMode(opts.ResolveImage)
	if err != nil {
		return invalidStackError(err)
	}

	project, err := projects.LoadComposeProjectFromContent(ctx, types.ComposeContentOptions{
		SharedVariables: opts.SharedVariables,
		ProjectName:     stackName,
		ComposeContent:  opts.ComposeContent,
		OverrideContent: opts.OverrideContent,
		EnvContent:      opts.EnvContent,
		WorkingDir:      opts.WorkingDir,
		PathMapper:      opts.PathMapper,
	})
	if err != nil {
		return invalidStackCompose(err)
	}
	if project.Name == "" {
		project.Name = stackName
	}

	adoptedName, adoptedService, err := deploymentServiceIdentity(ctx, dockerClient, project, opts)
	if err != nil {
		return err
	}

	existingServices, err := listOwnedServices(ctx, dockerClient, ownerLabel, stackName)
	if err != nil {
		return err
	}

	if adoptedService != nil {
		if adoptedService.Spec.Labels[ownerLabel] == "" && len(existingServices) > 0 {
			return invalidStackError(fmt.Errorf("source %q already owns running services", stackName))
		}
		existingServices[adoptedService.Spec.Name] = *adoptedService
	}

	configPlans, err := planConfigs(ctx, project, ns, opts.BundleRoot)
	if err != nil {
		return invalidStackError(err)
	}
	secretPlans, err := planSecrets(ctx, project, ns, opts.BundleRoot)
	if err != nil {
		return invalidStackError(err)
	}
	dependencies, err := stackDependencies(project)
	if err != nil {
		return invalidStackError(err)
	}
	if len(dependencies) > 0 && opts.CheckDependencies != nil {
		if checkErr := opts.CheckDependencies(ctx, dependencies); checkErr != nil {
			return checkErr
		}
	}
	stackLabels := map[string]string{ownerLabel: stackName}

	networkNameByKey, err := ensureSwarmNetworks(ctx, dockerClient, project, ns, stackLabels)
	if err != nil {
		return err
	}

	if ensureSwarmVolumesErr := ensureSwarmVolumes(ctx, dockerClient, project, ns, stackLabels); ensureSwarmVolumesErr != nil {
		return ensureSwarmVolumesErr
	}

	configMetaByKey, err := ensurePlannedFileResources(
		ctx,
		configPlans,
		stackLabels,
		configFileResourceAdapter(dockerClient),
	)
	if err != nil {
		return err
	}

	secretMetaByKey, err := ensurePlannedFileResources(
		ctx,
		secretPlans,
		stackLabels,
		secretFileResourceAdapter(dockerClient),
	)
	if err != nil {
		return err
	}

	desiredServices, err := reconcileStackServices(
		ctx,
		dockerClient,
		project,
		ns,
		stackLabels,
		networkNameByKey,
		configMetaByKey,
		secretMetaByKey,
		existingServices,
		adoptedName,
		opts,
		resolveMode,
	)
	if err != nil {
		return err
	}

	if opts.Prune {
		for _, name := range slices.Sorted(maps.Keys(existingServices)) {
			svc := existingServices[name]
			if _, ok := desiredServices[name]; ok {
				continue
			}
			if _, serviceRemoveErr := dockerClient.ServiceRemove(ctx, svc.ID, dockerclient.ServiceRemoveOptions{}); serviceRemoveErr != nil {
				return fmt.Errorf("failed to remove swarm service %s: %w", name, serviceRemoveErr)
			}
		}
	}

	return nil
}

// stackDependencies reads cross-stack readiness gates without changing the Compose payload.
func stackDependencies(project *composegotypes.Project) ([]string, error) {
	metadata, _ := project.Extensions["x-hivemind"].(map[string]any)
	value, exists := metadata["depends_on"]
	if !exists {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, errors.New("x-hivemind.depends_on must be a list of Swarm service names")
	}
	dependencies := make([]string, 0, len(items))
	for _, item := range items {
		name, valid := item.(string)
		if !valid || name == "" || strings.TrimSpace(name) != name {
			return nil, errors.New("x-hivemind.depends_on must list exact Swarm service names")
		}
		for key := range project.Services {
			if name == project.Name+"_"+key {
				return nil, fmt.Errorf("readiness dependency %q belongs to the stack being deployed", name)
			}
		}
		if !slices.Contains(dependencies, name) {
			dependencies = append(dependencies, name)
		}
	}
	return dependencies, nil
}

func deploymentServiceIdentity(ctx context.Context, client *dockerclient.Client, project *composegotypes.Project, opts StackDeployOptions) (string, *swarm.Service, error) {
	if !opts.IndependentService {
		return resolveAdoptedService(ctx, client, project, opts.Name, opts.AllowServiceAdoption)
	}
	if len(project.Services) != 1 {
		return "", nil, invalidStackError(errors.New("an independent service source must define exactly one service"))
	}
	key := slices.Collect(maps.Keys(project.Services))[0]
	current, err := client.ServiceInspect(ctx, opts.Name, dockerclient.ServiceInspectOptions{})
	if errdefs.IsNotFound(err) {
		return key, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	spec := current.Service.Spec
	if spec.Labels[types.SwarmServiceSourceLabel] == opts.Name && spec.Labels[types.SwarmStackNamespaceLabel] == "" {
		return key, &current.Service, nil
	}
	metadata, _ := project.Extensions["x-hivemind"].(map[string]any)
	recordedID, _ := metadata["adopted-service"].(string)
	if opts.AllowServiceAdoption && recordedID == current.Service.ID && spec.Labels[types.SwarmStackNamespaceLabel] == "" &&
		spec.Labels[types.SwarmServiceSourceLabel] == "" {
		return key, &current.Service, nil
	}
	return "", nil, invalidStackError(fmt.Errorf("service %q exists and belongs to another source", opts.Name))
}

// Only the recorded standalone service can be attached to this stack. Once
// attached, ordinary stack ownership controls subsequent deployments.
func resolveAdoptedService(ctx context.Context, dockerClient *dockerclient.Client, project *composegotypes.Project, stackName string, allowAdoption bool) (string, *swarm.Service, error) {
	metadata, _ := project.Extensions["x-hivemind"].(map[string]any)
	rawID, specified := metadata["adopted-service"]
	if !specified {
		return "", nil, nil
	}
	id, ok := rawID.(string)
	if !ok || id == "" {
		return "", nil, invalidStackError(errors.New("adopted-service must be a Swarm service ID"))
	}
	if _, exists := project.Services[stackName]; !exists {
		return "", nil, invalidStackError(fmt.Errorf("the adopted service must keep the Compose service key %q", stackName))
	}
	result, err := dockerClient.ServiceInspect(ctx, stackName, dockerclient.ServiceInspectOptions{})
	if errdefs.IsNotFound(err) {
		return stackName, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	service := result.Service
	owner := service.Spec.Labels[types.SwarmStackNamespaceLabel]
	if service.Spec.Name == stackName && owner == stackName {
		return stackName, &service, nil
	}
	if service.ID != id || service.Spec.Name != stackName || owner != "" {
		return "", nil, invalidStackError(fmt.Errorf("service %q does not match the recorded standalone service", stackName))
	}
	if !allowAdoption {
		return "", nil, fmt.Errorf("adopting an existing Swarm service requires permission to update it: %w", errdefs.ErrPermissionDenied)
	}
	return stackName, &service, nil
}

func reconcileStackServices(
	ctx context.Context,
	dockerClient *dockerclient.Client,
	project *composegotypes.Project,
	ns namespace,
	stackLabels map[string]string,
	networkNameByKey map[string]string,
	configMetaByKey map[string]resourceMeta,
	secretMetaByKey map[string]resourceMeta,
	existingServices map[string]swarm.Service,
	adoptedName string,
	opts StackDeployOptions,
	resolveMode string,
) (map[string]struct{}, error) {
	desiredServices := map[string]struct{}{}

	for _, key := range slices.Sorted(maps.Keys(project.Services)) {
		service := project.Services[key]
		service.Name = cmp.Or(service.Name, key)
		spec, err := buildServiceSpec(service, ns, stackLabels, networkNameByKey, configMetaByKey, secretMetaByKey, project.Volumes)
		if err != nil {
			return nil, invalidStackError(fmt.Errorf("service %s: %w", service.Name, err))
		}
		if key == adoptedName {
			spec.Name = opts.Name
		}
		desiredServices[spec.Name] = struct{}{}

		if existing, ok := existingServices[spec.Name]; ok {
			if updateSwarmServiceErr := updateSwarmService(ctx, dockerClient, existing, spec, opts.WithRegistryAuth, opts.RegistryAuthForImage, resolveMode); updateSwarmServiceErr != nil {
				return nil, updateSwarmServiceErr
			}
			continue
		}

		if createSwarmServiceErr := createSwarmService(ctx, dockerClient, spec, opts.WithRegistryAuth, opts.RegistryAuthForImage, resolveMode); createSwarmServiceErr != nil {
			return nil, createSwarmServiceErr
		}
	}

	return desiredServices, nil
}

func listOwnedServices(ctx context.Context, dockerClient *dockerclient.Client, label, stackName string) (map[string]swarm.Service, error) {
	filter := make(dockerclient.Filters).Add("label", fmt.Sprintf("%s=%s", label, stackName))
	servicesResult, err := dockerClient.ServiceList(ctx, dockerclient.ServiceListOptions{Filters: filter})
	if err != nil {
		return nil, fmt.Errorf("failed to list swarm services: %w", err)
	}
	services := servicesResult.Items

	byName := make(map[string]swarm.Service, len(services))
	for _, service := range services {
		byName[service.Spec.Name] = service
	}
	return byName, nil
}

func createSwarmService(
	ctx context.Context,
	dockerClient *dockerclient.Client,
	spec swarm.ServiceSpec,
	withRegistryAuth bool,
	registryAuthForImage func(context.Context, string) (string, error),
	resolveMode string,
) error {
	encodedRegistryAuth, err := resolveRegistryAuthForSpec(ctx, spec, withRegistryAuth, registryAuthForImage)
	if err != nil {
		return err
	}
	queryRegistry := resolveMode == resolveImageAlways || resolveMode == resolveImageChanged
	opts := dockerclient.ServiceCreateOptions{
		Spec:          spec,
		QueryRegistry: queryRegistry,
	}
	opts.EncodedRegistryAuth = cmp.Or(encodedRegistryAuth, opts.EncodedRegistryAuth)
	if _, serviceCreateErr := dockerClient.ServiceCreate(ctx, opts); serviceCreateErr != nil {
		return fmt.Errorf("failed to create swarm service %s: %w", spec.Name, serviceCreateErr)
	}
	return nil
}

func updateSwarmService(
	ctx context.Context,
	dockerClient *dockerclient.Client,
	existing swarm.Service,
	spec swarm.ServiceSpec,
	withRegistryAuth bool,
	registryAuthForImage func(context.Context, string) (string, error),
	resolveMode string,
) error {
	encodedRegistryAuth, err := resolveRegistryAuthForSpec(ctx, spec, withRegistryAuth, registryAuthForImage)
	if err != nil {
		return err
	}
	queryRegistry := shouldQueryRegistryOnUpdate(resolveMode, existing, spec)
	if !queryRegistry {
		preserveExistingImageResolution(&spec, existing)
	}
	// Do not force task rescheduling on no-op updates.
	spec.TaskTemplate.ForceUpdate = existing.Spec.TaskTemplate.ForceUpdate

	opts := dockerclient.ServiceUpdateOptions{
		Version:       existing.Version,
		Spec:          spec,
		QueryRegistry: queryRegistry,
	}
	if encodedRegistryAuth != "" {
		opts.EncodedRegistryAuth = encodedRegistryAuth
		opts.RegistryAuthFrom = swarm.RegistryAuthFromSpec
	} else {
		opts.RegistryAuthFrom = swarm.RegistryAuthFromPreviousSpec
	}

	if _, serviceUpdateErr := dockerClient.ServiceUpdate(ctx, existing.ID, opts); serviceUpdateErr != nil {
		if strings.Contains(serviceUpdateErr.Error(), "service does not have a previous spec") {
			opts.RegistryAuthFrom = ""
			if _, retryErr := dockerClient.ServiceUpdate(ctx, existing.ID, opts); retryErr != nil {
				return fmt.Errorf("failed to update swarm service %s: %w", spec.Name, retryErr)
			}
			return nil
		}
		return fmt.Errorf("failed to update swarm service %s: %w", spec.Name, serviceUpdateErr)
	}
	return nil
}

func normalizeResolveImageMode(value string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(value))
	if mode == "" {
		return resolveImageAlways, nil
	}
	switch mode {
	case resolveImageAlways, resolveImageChanged, resolveImageNever:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid resolve image mode %q: expected always, changed, or never", value)
	}
}

func shouldQueryRegistryOnUpdate(resolveMode string, existing swarm.Service, desired swarm.ServiceSpec) bool {
	switch resolveMode {
	case resolveImageAlways:
		return true
	case resolveImageChanged:
		desiredImage := strings.TrimSpace(resolveServiceImage(desired))
		return desiredImage != "" && !serviceImagesMatch(desiredImage, resolveServiceImage(existing.Spec))
	default:
		return false
	}
}

func resolveServiceImage(spec swarm.ServiceSpec) string {
	if spec.TaskTemplate.ContainerSpec == nil {
		return ""
	}
	return spec.TaskTemplate.ContainerSpec.Image
}

func preserveExistingImageResolution(spec *swarm.ServiceSpec, existing swarm.Service) {
	if spec.TaskTemplate.ContainerSpec == nil || existing.Spec.TaskTemplate.ContainerSpec == nil {
		return
	}
	if serviceImagesMatch(resolveServiceImage(*spec), resolveServiceImage(existing.Spec)) {
		spec.TaskTemplate.ContainerSpec.Image = existing.Spec.TaskTemplate.ContainerSpec.Image
		if existing.Spec.TaskTemplate.Placement == nil || len(existing.Spec.TaskTemplate.Placement.Platforms) == 0 {
			return
		}
		placement := kit.FromPtr(spec.TaskTemplate.Placement)
		spec.TaskTemplate.Placement = &swarm.Placement{
			Constraints: placement.Constraints,
			Preferences: placement.Preferences,
			MaxReplicas: placement.MaxReplicas,
			Platforms:   slices.Clone(existing.Spec.TaskTemplate.Placement.Platforms),
		}
	}
}

func serviceImagesMatch(desired, existing string) bool {
	desired = strings.TrimSpace(desired)
	existing = strings.TrimSpace(existing)
	// A tag-only source can retain its resolved digest; an explicit pin must match.
	if !strings.Contains(desired, "@") {
		existing, _, _ = strings.Cut(existing, "@")
	}
	desiredRef, desiredErr := reference.ParseNormalizedNamed(desired)
	existingRef, existingErr := reference.ParseNormalizedNamed(existing)
	if desiredErr != nil || existingErr != nil {
		return desired == existing
	}
	if desiredPin, pinned := desiredRef.(reference.Canonical); pinned {
		existingPin, existingPinned := existingRef.(reference.Canonical)
		return existingPinned && reference.FamiliarName(desiredRef) == reference.FamiliarName(existingRef) && desiredPin.Digest() == existingPin.Digest()
	}
	return reference.FamiliarString(reference.TagNameOnly(desiredRef)) == reference.FamiliarString(reference.TagNameOnly(existingRef))
}

func resolveRegistryAuthForSpec(
	ctx context.Context,
	spec swarm.ServiceSpec,
	withRegistryAuth bool,
	registryAuthForImage func(context.Context, string) (string, error),
) (string, error) {
	if !withRegistryAuth || registryAuthForImage == nil {
		return "", nil
	}

	image := resolveServiceImage(spec)
	if strings.TrimSpace(image) == "" {
		return "", nil
	}

	encodedRegistryAuth, err := registryAuthForImage(ctx, image)
	if err != nil {
		return "", fmt.Errorf("failed to resolve registry auth for image %s: %w", image, err)
	}

	return encodedRegistryAuth, nil
}
