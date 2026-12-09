package project

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"

	"kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

// ReviewRepositorySecrets uses the deploy host's SOPS configuration. Import-only
// keys can resolve a file when the host can read its encrypted replacement.
func (s *ProjectService) ReviewRepositorySecrets(
	ctx context.Context, entry string, files []projects.SyncFile, req types.GitComposeSourceImportRequest,
) ([]projects.SyncFile, types.StackImportReview, error) {
	review := types.StackImportReview{Match: "new", Differences: []string{}, Outstanding: []string{}}
	identity, err := projectImportIdentity(req.SOPSAgeIdentity)
	if err != nil {
		return nil, review, err
	}
	available := make(map[string][]byte, len(files))
	positions := make(map[string]int, len(files))
	for index, file := range files {
		available[file.RelativePath] = file.Content
		positions[file.RelativePath] = index
	}
	paths, err := repositoryProjectSecretPaths(available, entry)
	if err != nil {
		return nil, review, err
	}
	recipients := s.settingsService.GetStringSetting(ctx, "swarmSopsAgeRecipients")
	result := slices.Clone(files)
	for _, filename := range slices.Sorted(maps.Keys(paths)) {
		content, present := available[filename]
		if !present {
			review.Outstanding = append(review.Outstanding, filename)
			continue
		}
		if _, decryptErr := libswarm.DecryptSourceFile(content, filename); decryptErr == nil {
			continue
		}
		if protected, ok := rewrapProjectImportSecret(identity, content, filename, recipients); ok {
			result[positions[filename]].Content = protected
		} else {
			review.Outstanding = append(review.Outstanding, filename)
		}
	}
	state, err := json.Marshal(struct {
		Files       map[string][]byte
		Entry, Name string
		Outstanding []string
	}{available, entry, req.ProjectName, review.Outstanding}, json.Deterministic(true))
	if err != nil {
		return nil, review, err
	}
	review.Revision = kit.SHA256Hex(string(state))
	if req.ReviewRevision != "" && req.ReviewRevision != review.Revision {
		return nil, review, common.Classify(common.ErrConflict, errors.New("the project source or available keys changed; review the import again"))
	}
	if len(req.SecretReplacements) == 0 {
		return result, review, nil
	}
	if req.ReviewRevision == "" {
		return nil, review, common.Classify(common.ErrBadRequest, errors.New("review the project before supplying replacement secrets"))
	}
	result, err = replaceProjectImportSecrets(result, positions, review.Outstanding, req.SecretReplacements, recipients)
	return result, review, err
}

func repositoryProjectSecretPaths(files map[string][]byte, entry string) (map[string]bool, error) {
	environment := make(projects.EnvMap)
	for _, variable := range projects.ParseEnvContent(string(files[".env"])) {
		environment[variable.Key] = variable.Value
	}
	entries := []string{entry}
	for _, override := range projects.ComposeOverrideFileCandidates {
		if _, exists := files[override]; exists {
			entries = append(entries, override)
		}
	}
	return projectFileProtection(files, entries, environment, true)
}

func projectImportIdentity(key string) (*libswarm.SourceAgeIdentity, error) {
	if key == "" {
		return nil, nil
	}
	identity, err := libswarm.ParseSourceAgeIdentity(key)
	if err != nil {
		return nil, common.Classify(common.ErrBadRequest, err)
	}
	return identity, nil
}

func rewrapProjectImportSecret(identity *libswarm.SourceAgeIdentity, content []byte, filename, recipients string) ([]byte, bool) {
	if identity == nil || recipients == "" {
		return nil, false
	}
	plain, err := identity.Decrypt(content, filename)
	if err != nil {
		return nil, false
	}
	protected, err := protectProjectImportSecret(plain, filename, recipients)
	return protected, err == nil
}

func protectProjectImportSecret(plain []byte, filename, recipients string) ([]byte, error) {
	protected, err := libswarm.EncryptSourceSecret(plain, filename, recipients)
	if err != nil {
		return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("could not protect %s: %w", filename, err))
	}
	if _, decryptErr := libswarm.DecryptSourceFile(protected, filename); decryptErr != nil {
		return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("the deploy host's keys cannot read the protected file %s", filename))
	}
	return protected, nil
}

func replaceProjectImportSecrets(files []projects.SyncFile, positions map[string]int, outstanding []string, replacements map[string]string, recipients string) ([]projects.SyncFile, error) {
	for _, filename := range slices.Sorted(maps.Keys(replacements)) {
		value := replacements[filename]
		if !slices.Contains(outstanding, filename) || value == "" || len(value) > 500*1024 {
			return nil, common.Classify(common.ErrBadRequest, errors.New("supply values of at most 500 KiB for outstanding project secret files"))
		}
		protected, err := protectProjectImportSecret([]byte(value), filename, recipients)
		if err != nil {
			return nil, err
		}
		if index, present := positions[filename]; present {
			files[index].Content = protected
		} else {
			files = append(files, projects.SyncFile{RelativePath: filename, Content: protected})
		}
	}
	return files, nil
}
