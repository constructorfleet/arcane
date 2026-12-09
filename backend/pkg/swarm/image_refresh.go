package swarm

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/distribution/reference"
	"github.com/moby/moby/api/types/swarm"
	"github.com/moby/moby/client"

	"getarcane.dev/types/v3"
)

type imageRefreshPlan struct {
	service swarm.Service
	image   string
	auth    string
}

const deployedImageLabel = "com.docker.stack.image"

// serviceImageRefreshReference uses the image as it was declared when the current
// Service spec was deployed. A running digest alone cannot identify a floating
// tag because it may have been an explicit pin in the deployment source.
func serviceImageRefreshReference(spec swarm.ServiceSpec) (string, error) {
	image := strings.TrimSpace(resolveServiceImage(spec))
	if image == "" {
		return "", nil
	}
	declared := strings.TrimSpace(spec.Labels[deployedImageLabel])
	if declared == "" {
		declared = image
	}
	parsed, err := reference.ParseNormalizedNamed(declared)
	if err != nil {
		return "", fmt.Errorf("parse declared image %q: %w", declared, err)
	}
	if _, pinned := parsed.(reference.Canonical); pinned || !serviceImagesMatch(declared, image) {
		return "", nil
	}
	return reference.FamiliarString(reference.TagNameOnly(parsed)), nil
}

// RefreshServiceImages resolves the existing image tags before applying any
// changes, and submits only image changes against the inspected spec versions.
func RefreshServiceImages(
	ctx context.Context,
	dockerClient *client.Client,
	services []swarm.Service,
	authForImage func(context.Context, string) (string, error),
) (types.SwarmImageRefreshResult, error) {
	result := types.SwarmImageRefreshResult{}
	var plans []imageRefreshPlan
	for _, service := range services {
		configured, err := serviceImageRefreshReference(service.Spec)
		if err != nil {
			return result, err
		}
		if configured == "" {
			result.Skipped++
			continue
		}
		auth, err := authForImage(ctx, configured)
		if err != nil {
			return result, err
		}
		resolved, err := dockerClient.DistributionInspect(ctx, configured, client.DistributionInspectOptions{EncodedRegistryAuth: auth})
		if err != nil {
			return result, fmt.Errorf("resolve %s for %s: %w", configured, service.Spec.Name, err)
		}
		digest := resolved.Descriptor.Digest
		if digestErr := digest.Validate(); digestErr != nil {
			return result, fmt.Errorf("invalid registry digest for %s: %w", configured, digestErr)
		}
		_, current, _ := strings.Cut(resolveServiceImage(service.Spec), "@")
		if current == digest.String() {
			result.Unchanged++
			continue
		}
		plans = append(plans, imageRefreshPlan{service: service, image: configured + "@" + digest.String(), auth: auth})
	}

	for _, plan := range plans {
		spec := plan.service.Spec
		container := *spec.TaskTemplate.ContainerSpec
		container.Image = plan.image
		spec.TaskTemplate.ContainerSpec = &container
		options := client.ServiceUpdateOptions{
			Version:             plan.service.Version,
			Spec:                spec,
			EncodedRegistryAuth: plan.auth,
			RegistryAuthFrom:    swarm.RegistryAuthFromSpec,
		}
		updated, err := dockerClient.ServiceUpdate(ctx, plan.service.ID, options)
		if err != nil {
			return result, fmt.Errorf("updated %d service images before %s failed: %w", result.Updated, spec.Name, err)
		}
		result.Updated++
		result.Warnings = slices.Concat(result.Warnings, updated.Warnings)
	}
	return result, nil
}
