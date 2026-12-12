package stacks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/moby/moby/client"
	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type (
	importCompose struct {
		Services map[string]map[string]any
		Configs  map[string]map[string]any
		Secrets  map[string]map[string]any
		Networks map[string]any
		Volumes  map[string]any
	}

	stackImportInputs struct {
		configs map[string]map[string]any
		secrets map[string]map[string]any
	}
	stackImportResolution struct {
		outstanding        []string
		unlocked           []string
		needsDeploymentKey []string
	}
)

var errImportDeploymentKey = errors.New("the cluster needs a deployment key to protect the replacement")

func CheckStackImportPermission(ctx context.Context, environmentID string, request types.StackImportReconciliation) error {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	required := []string{authz.PermSwarmStacksRead, authz.PermSwarmServicesRead}
	if request.Candidate.ServiceSource {
		required = append(required, authz.PermSwarmServicesCreate)
	}
	if request.SOPSAgeIdentity != "" || len(request.SecretReplacements) > 0 {
		required = append(required, authz.PermSwarmSecretsUpdate)
	}
	for _, permission := range required {
		if !permissions.Allows(permission, environmentID) {
			return common.Classify(common.ErrForbidden, fmt.Errorf("permission denied: %s", permission))
		}
	}
	return nil
}

func (s *Service) ReconcileStackImport(ctx context.Context, environmentID, name string, request types.StackImportReconciliation) (*types.StackImportResult, error) {
	if err := libswarm.ValidateStackName(name); err != nil {
		return nil, common.Classify(common.ErrBadRequest, err)
	}
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	ctx, unlock := s.lockSource(IndependentServiceSource(ctx, request.Candidate.ServiceSource))
	defer unlock()
	ctx, err := s.clusterSOPS(ctx)
	if err != nil {
		return nil, err
	}
	store, err := s.sourceStore(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	if refreshErr := store.refresh(ctx); refreshErr != nil {
		return nil, refreshErr
	}
	saved, err := s.GetStackSource(ctx, environmentID, name)
	if err != nil && !errdefs.IsNotFound(err) {
		return nil, err
	}
	permissions, _ := middleware.PermissionsFromContext(ctx)
	candidate, observed, err := s.importObserved(ctx, environmentID, name, request.Candidate,
		permissions.Allows(authz.PermSwarmConfigsRead, environmentID))
	if err != nil {
		return nil, err
	}

	identity, err := stackImportIdentity(permissions, environmentID, request)
	if err != nil {
		return nil, err
	}
	recipients := s.sopsRecipients(ctx)
	candidate, review, err := reviewStackImport(ctx, candidate, saved, observed, identity, recipients)
	if err != nil {
		return nil, common.Classify(common.ErrBadRequest, err)
	}
	result := &types.StackImportResult{Review: review}
	if request.ReviewRevision == "" {
		return result, nil
	}
	if request.ReviewRevision != review.Revision {
		return nil, common.Classify(common.ErrConflict, errors.New("the repository, observed state, or saved bundle changed; review the import again"))
	}
	if replaceErr := applySecretReplacements(ctx, &candidate, &result.Review, request.SecretReplacements, recipients); replaceErr != nil {
		if errors.Is(replaceErr, errImportDeploymentKey) && s.db != nil {
			result.Review.NeedsDeploymentKey = slices.Sorted(maps.Keys(request.SecretReplacements))
			return result, nil
		}
		return nil, common.Classify(common.ErrBadRequest, replaceErr)
	}
	if saved == nil {
		result.Source, err = s.CreateStackSource(ctx, environmentID, name, candidate)
		return result, err
	}
	if !permissions.Allows(authz.PermSwarmStacksUpdate, environmentID) ||
		(candidate.ServiceSource && !permissions.Allows(authz.PermSwarmServicesUpdate, environmentID)) {
		return nil, common.Classify(common.ErrForbidden, errors.New("permission denied to update the saved bundle"))
	}
	if !candidate.ServiceSource {
		policy, policyErr := s.ContinuousDeployment(ctx, environmentID, name)
		if policyErr != nil {
			return nil, policyErr
		}
		if policy.Enabled && !s.settingsService.GetBoolSetting(ctx, "manualStackRelease") {
			return nil, common.Classify(common.ErrConflict, errors.New("disable continuous deployment before replacing the saved bundle"))
		}
	}
	result.Source, err = s.UpdateStackSource(ctx, environmentID, name, StackSourceUpdate{
		Source:    candidate,
		Submitted: map[string]bool{"composeContent": true, "overrideContent": true, "envContent": true, "files": true},
	})
	return result, err
}

func (s *Service) importObserved(
	ctx context.Context, environmentID, name string, candidate types.SwarmStackSource, recoverConfigs bool,
) (types.SwarmStackSource, *types.SwarmObservedCompose, error) {
	options := observedComposeOptions{StackName: name}
	options.RecoverConfigs = recoverConfigs
	if _, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote && candidate.ServiceSource {
		var document map[string]any
		if err := yaml.Unmarshal([]byte(candidate.ComposeContent), &document); err != nil {
			return candidate, nil, common.Classify(common.ErrBadRequest, err)
		}
		metadata, _ := document["x-hivemind"].(map[string]any)
		options.ServiceID, _ = metadata["adopted-service"].(string)
	} else if candidate.ServiceSource {
		if managerErr := s.ensureManager(ctx); managerErr != nil {
			return candidate, nil, managerErr
		}
		services, listErr := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ServiceListResult, error) {
			return dockerClient.ServiceList(ctx, client.ServiceListOptions{Filters: make(client.Filters).Add("name", name)})
		})
		if listErr != nil {
			return candidate, nil, listErr
		}
		for _, service := range services.Items {
			if service.Spec.Name == name && service.Spec.Labels[types.SwarmStackNamespaceLabel] == "" {
				options.ServiceID = service.ID
				break
			}
		}
	}
	var err error
	var observed *types.SwarmObservedCompose
	if !candidate.ServiceSource || options.ServiceID != "" {
		observed, err = s.readObservedCompose(ctx, environmentID, options)
		if err != nil && !errdefs.IsNotFound(err) {
			return candidate, nil, err
		}
	}
	if candidate.ServiceSource && options.ServiceID != "" {
		candidate.ComposeContent, err = bindImportedService(candidate.ComposeContent, options.ServiceID)
		if err != nil {
			return candidate, nil, common.Classify(common.ErrBadRequest, err)
		}
	}
	return candidate, observed, nil
}

func stackImportIdentity(permissions *authz.PermissionSet, environmentID string, request types.StackImportReconciliation) (*libswarm.SourceAgeIdentity, error) {
	if (request.SOPSAgeIdentity != "" || len(request.SecretReplacements) > 0) && !permissions.Allows(authz.PermSwarmSecretsUpdate, environmentID) {
		return nil, common.Classify(common.ErrForbidden, errors.New("permission denied to resolve secret files"))
	}
	if request.SOPSAgeIdentity == "" {
		return nil, nil
	}
	identity, err := libswarm.ParseSourceAgeIdentity(request.SOPSAgeIdentity)
	if err != nil {
		return nil, common.Classify(common.ErrBadRequest, err)
	}
	return identity, nil
}

func applySecretReplacements(ctx context.Context, candidate *types.SwarmStackSource, review *types.StackImportReview, replacements map[string]string, recipients string) error {
	if len(replacements) == 0 {
		return nil
	}
	files := stackImportFiles(candidate.Files)
	for path, value := range replacements {
		if !strings.HasPrefix(path, "secrets/") || !slices.Contains(review.Outstanding, path) {
			return errors.New("only outstanding secret files in this review can be replaced")
		}
		if value == "" || len(value) > 500*1024 {
			return errors.New("each replacement must contain between 1 and 512000 bytes")
		}
		if strings.TrimSpace(recipients) == "" {
			return errImportDeploymentKey
		}
		protected, err := libswarm.EncryptSourceSecret([]byte(value), path, recipients)
		if err != nil {
			return fmt.Errorf("could not protect %s: %w", path, err)
		}
		if stackSecretNeedsKey(ctx, path, protected) {
			return errImportDeploymentKey
		}
		files[path] = types.SwarmSyncFile{RelativePath: path, Content: protected}
	}
	candidate.Files = slices.Collect(maps.Values(files))
	slices.SortFunc(candidate.Files, func(a, b types.SwarmSyncFile) int { return strings.Compare(a.RelativePath, b.RelativePath) })
	review.Outstanding = slices.DeleteFunc(review.Outstanding, func(path string) bool {
		_, resolved := replacements[path]
		return resolved
	})
	return nil
}

func bindImportedService(content, id string) (string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(content), &document); err != nil {
		return "", err
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return "", errors.New("the imported service needs a Compose mapping")
	}
	root := document.Content[0]
	var metadata *yaml.Node
	for index := 0; index < len(root.Content); index += 2 {
		if root.Content[index].Value == "x-hivemind" {
			metadata = root.Content[index+1]
			break
		}
	}
	if metadata == nil {
		metadata = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "x-hivemind"}, metadata)
	}
	if metadata.Kind != yaml.MappingNode {
		return "", errors.New("x-hivemind must be a mapping")
	}
	for index := 0; index < len(metadata.Content); index += 2 {
		if metadata.Content[index].Value == "adopted-service" {
			return "", errors.New("remove imported adopted-service metadata before onboarding")
		}
	}
	metadata.Content = append(metadata.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "adopted-service"},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: id},
	)
	data, err := yaml.Marshal(&document)
	return string(data), err
}

func parseStackImport(source types.SwarmStackSource) (importCompose, error) {
	var compose importCompose
	for _, content := range []string{source.ComposeContent, source.OverrideContent} {
		if strings.TrimSpace(content) == "" {
			continue
		}
		var overlay importCompose
		if err := yaml.Unmarshal([]byte(content), &overlay); err != nil {
			return compose, err
		}
		compose.Services = mergeStackImportFields(compose.Services, overlay.Services)
		compose.Configs = mergeStackImportFields(compose.Configs, overlay.Configs)
		compose.Secrets = mergeStackImportFields(compose.Secrets, overlay.Secrets)
		compose.Networks = mergeStackImportFields(compose.Networks, overlay.Networks)
		compose.Volumes = mergeStackImportFields(compose.Volumes, overlay.Volumes)
	}
	return compose, nil
}

func mergeStackImportFields[V any](base, extra map[string]V) map[string]V {
	if base == nil {
		return extra
	}
	for key, value := range extra {
		before, oldMap := any(base[key]).(map[string]any)
		after, newMap := any(value).(map[string]any)
		if oldMap && before != nil && newMap {
			maps.Copy(before, after)
		} else {
			base[key] = value
		}
	}
	return base
}

func stackImportFile(composePath string, definition map[string]any) string {
	file, ok := definition["file"].(string)
	if !ok || file == "" || strings.ContainsAny(file, "\\$") || path.IsAbs(file) {
		return ""
	}
	filename := path.Join(path.Dir(composePath), file)
	if !filepath.IsLocal(filename) || filename == "." {
		return ""
	}
	return filename
}

func reviewStackImport(
	ctx context.Context,
	candidate types.SwarmStackSource, saved *types.SwarmStackSource, observed *types.SwarmObservedCompose,
	identity *libswarm.SourceAgeIdentity, recipients string,
) (types.SwarmStackSource, types.StackImportReview, error) {
	review := types.StackImportReview{Match: "new", Observed: observed != nil, Differences: []string{}, Outstanding: []string{}}
	composeDir := path.Dir(candidate.ComposePath)
	candidate.OverrideContent = reservedFileContent(candidate.OverrideContent, path.Join(composeDir, swarmStackOverrideFilename), candidate.Files)
	candidate.EnvContent = reservedFileContent(candidate.EnvContent, path.Join(composeDir, swarmStackEnvFilename), candidate.Files)
	incoming, err := parseStackImport(candidate)
	if err != nil {
		return candidate, review, err
	}
	if len(incoming.Services) == 0 {
		return candidate, review, errors.New("the imported Compose has no services")
	}
	if candidate.ServiceSource && len(incoming.Services) != 1 {
		return candidate, review, errors.New("an independent service source must define exactly one service")
	}

	var previous importCompose
	var fromSaved map[string]types.SwarmSyncFile
	if saved != nil {
		review.Match = "saved"
		previous, err = parseStackImport(*saved)
		if err != nil {
			return candidate, review, err
		}
		fromSaved = stackImportFiles(saved.Files)
	}
	var fromObserved map[string]types.SwarmSyncFile
	if observed != nil {
		if saved == nil {
			review.Match = "observed"
		}
		fromObserved = observed.OwnedConfigs
	}
	switch review.Match {
	case "observed":
		baseline, baselineErr := parseStackImport(types.SwarmStackSource{ComposeContent: observed.ComposeContent})
		if baselineErr != nil {
			return candidate, review, baselineErr
		}
		review.Differences = observedServiceDifferences(baseline, incoming)
	case "saved":
		review.Differences = stackImportDifferences(previous, incoming)
	}
	original := candidate
	recovered, resolution, err := recoverStackImportFiles(
		ctx, candidate, stackImportInputs{configs: incoming.Configs, secrets: incoming.Secrets},
		saved, previous, fromSaved, fromObserved, identity, recipients,
	)
	if err != nil {
		return candidate, review, err
	}
	candidate = recovered
	review.Outstanding = resolution.outstanding
	review.NeedsDeploymentKey = resolution.needsDeploymentKey
	encoded, err := json.Marshal(struct {
		Saved       *types.SwarmStackSource
		Observed    *types.SwarmObservedCompose
		Unlocked    []string
		Outstanding []string
		Candidate   types.SwarmStackSource
	}{saved, observed, resolution.unlocked, resolution.outstanding, original}, json.Deterministic(true))
	if err != nil {
		return candidate, review, err
	}
	digest := sha256.Sum256(encoded)
	review.Revision = hex.EncodeToString(digest[:])
	return candidate, review, nil
}

func recoverStackImportFiles(
	ctx context.Context,
	candidate types.SwarmStackSource,
	inputs stackImportInputs,
	saved *types.SwarmStackSource,
	previous importCompose,
	fromSaved, fromObserved map[string]types.SwarmSyncFile,
	identity *libswarm.SourceAgeIdentity,
	recipients string,
) (types.SwarmStackSource, stackImportResolution, error) {
	resolution := stackImportResolution{outstanding: []string{}}
	candidate.Files = slices.Clone(candidate.Files)
	available := stackImportFiles(candidate.Files)
	for _, section := range []struct {
		incoming map[string]map[string]any
		prior    map[string]map[string]any
		isSecret bool
	}{
		{incoming: inputs.configs, prior: previous.Configs},
		{incoming: inputs.secrets, prior: previous.Secrets, isSecret: true},
	} {
		for _, key := range slices.Sorted(maps.Keys(section.incoming)) {
			definition := section.incoming[key]
			filename := stackImportFile(candidate.ComposePath, definition)
			if filename == "" {
				if _, fileBacked := definition["file"]; fileBacked {
					return candidate, resolution, fmt.Errorf("%s backing file must use a literal bundle-relative path", key)
				}
				continue
			}
			if section.isSecret && !strings.HasPrefix(filename, "secrets/") {
				return candidate, resolution, fmt.Errorf("secret %s must be stored under secrets/", key)
			}
			file, exists := available[filename]
			if !exists && saved != nil {
				priorPath := stackImportFile(saved.ComposePath, section.prior[key])
				file, exists = fromSaved[priorPath]
			}
			if !exists && !section.isSecret {
				name, _ := definition["name"].(string)
				if name == "" {
					name = key
				}
				file, exists = fromObserved[name]
			}
			if !exists {
				resolution.outstanding = append(resolution.outstanding, filename)
				continue
			}
			if _, present := available[filename]; !present {
				file.RelativePath = filename
				candidate.Files = append(candidate.Files, file)
				available[filename] = file
			}
			if !section.isSecret || !stackSecretNeedsKey(ctx, filename, file.Content) {
				continue
			}
			protected, decrypted := protectImportedSecret(ctx, identity, file.Content, filename, recipients)
			if protected == nil {
				if decrypted {
					resolution.needsDeploymentKey = append(resolution.needsDeploymentKey, filename)
				}
				resolution.outstanding = append(resolution.outstanding, filename)
				continue
			}
			index := slices.IndexFunc(candidate.Files, func(file types.SwarmSyncFile) bool {
				return file.RelativePath == filename
			})
			candidate.Files[index].Content = protected
			resolution.unlocked = append(resolution.unlocked, filename)
			available[filename] = candidate.Files[index]
		}
	}
	slices.Sort(resolution.outstanding)
	resolution.outstanding = slices.Compact(resolution.outstanding)
	slices.Sort(resolution.needsDeploymentKey)
	resolution.needsDeploymentKey = slices.Compact(resolution.needsDeploymentKey)
	slices.SortFunc(candidate.Files, func(a, b types.SwarmSyncFile) int { return strings.Compare(a.RelativePath, b.RelativePath) })
	return candidate, resolution, nil
}

// An import-only key can unlock a file for re-encryption, but the saved copy
// must still be readable by the deployment agent after the request ends.
func protectImportedSecret(ctx context.Context, identity *libswarm.SourceAgeIdentity, ciphertext []byte, filename, recipients string) ([]byte, bool) {
	if identity == nil {
		return nil, false
	}
	plaintext, err := identity.Decrypt(ciphertext, filename)
	if err != nil {
		return nil, false
	}
	protected, err := libswarm.EncryptSourceSecret(plaintext, filename, recipients)
	if err != nil || stackSecretNeedsKey(ctx, filename, protected) {
		return nil, true
	}
	return protected, true
}

func stackImportFiles(files []types.SwarmSyncFile) map[string]types.SwarmSyncFile {
	out := make(map[string]types.SwarmSyncFile, len(files))
	for _, file := range files {
		out[file.RelativePath] = file
	}
	return out
}

// The runtime export reconstructs defaults and normalizes Compose forms. Compare
// only service membership and unambiguous image references for observed stacks.
func observedServiceDifferences(baseline, incoming importCompose) []string {
	differences := []string{}
	for _, name := range slices.Sorted(maps.Keys(baseline.Services)) {
		if _, exists := incoming.Services[name]; !exists {
			differences = append(differences, name+": service removed")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(incoming.Services)) {
		next := incoming.Services[name]
		current, exists := baseline.Services[name]
		if !exists {
			differences = append(differences, name+": service added")
		} else if observedImageChanged(current, next) {
			differences = append(differences, name+": image")
		}
	}
	return differences
}

func observedImageChanged(current, next map[string]any) bool {
	before, _ := current["image"].(string)
	after, _ := next["image"].(string)
	if !strings.Contains(after, "@") {
		before, _, _ = strings.Cut(before, "@")
	}
	beforeImage, beforeErr := reference.ParseNormalizedNamed(before)
	afterImage, afterErr := reference.ParseNormalizedNamed(after)
	return beforeErr == nil && afterErr == nil &&
		reference.TagNameOnly(beforeImage).String() != reference.TagNameOnly(afterImage).String()
}

func stackImportDifferences(baseline, incoming importCompose) []string {
	differences := []string{}
	for _, name := range slices.Sorted(maps.Keys(baseline.Services)) {
		if _, exists := incoming.Services[name]; !exists {
			differences = append(differences, name+": service removed")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(incoming.Services)) {
		next := incoming.Services[name]
		current, exists := baseline.Services[name]
		if !exists {
			differences = append(differences, name+": service added")
			continue
		}
		for _, field := range []string{"image", "deploy", "configs", "secrets", "volumes", "networks", "ports", "environment", "command", "entrypoint"} {
			if !reflect.DeepEqual(next[field], current[field]) {
				differences = append(differences, name+": "+field)
			}
		}
	}
	for _, group := range []struct {
		before, after any
		name          string
	}{
		{before: baseline.Configs, after: incoming.Configs, name: "Config definitions"},
		{before: baseline.Secrets, after: incoming.Secrets, name: "Secret definitions"},
		{before: baseline.Networks, after: incoming.Networks, name: "Networks"},
		{before: baseline.Volumes, after: incoming.Volumes, name: "Volumes"},
	} {
		if !reflect.DeepEqual(group.before, group.after) {
			differences = append(differences, group.name)
		}
	}
	return differences
}
