package stacks

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/containerd/errdefs"
	"go.yaml.in/yaml/v4"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kit.getarcane.app/sys/crypto"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type (
	stackSharedInput struct {
		EnvironmentID string `gorm:"primaryKey"`
		Key           string `gorm:"primaryKey"`
		Content       string
		Secret        bool
	}

	stackInputBinding struct {
		EnvironmentID string `gorm:"primaryKey"`
		Stack         string `gorm:"primaryKey"`
		Path          string `gorm:"primaryKey"`
		ExternalKey   string
		ExternalName  string
		InputKey      string
		Input         stackSharedInput `gorm:"foreignKey:EnvironmentID,InputKey;references:EnvironmentID,Key;constraint:OnDelete:RESTRICT"`
		ServiceSource bool             `gorm:"primaryKey"`
		Overridden    bool
		Pending       bool
	}
)

var sharedInputKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,127}$`)

func (stackSharedInput) TableName() string  { return "swarm_stack_shared_inputs" }
func (stackInputBinding) TableName() string { return "swarm_stack_input_bindings" }

func badSharedInput(message string) error {
	return common.Classify(common.ErrBadRequest, errors.New(message))
}

func stackBindings(db *gorm.DB, environmentID, stack string, serviceSource bool) *gorm.DB {
	return db.Model(&stackInputBinding{}).Where("environment_id = ? AND stack = ? AND service_source = ?", environmentID, stack, serviceSource)
}

func (s *Service) ListSharedInputs(ctx context.Context, environmentID string) ([]types.StackSharedInput, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	environmentID = sourceScopeID(ctx, environmentID)
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	db := s.db.WithContext(ctx)
	var inputs []stackSharedInput
	if err := db.Where("environment_id = ?", environmentID).Order("key").Find(&inputs).Error; err != nil {
		return nil, err
	}
	var bindings []stackInputBinding
	if err := db.Where("environment_id = ?", environmentID).Order("stack, service_source, path").Find(&bindings).Error; err != nil {
		return nil, err
	}
	byKey := make(map[string][]types.StackInputBinding, len(inputs))
	for _, binding := range bindings {
		byKey[binding.InputKey] = append(byKey[binding.InputKey], types.StackInputBinding{
			Stack: binding.Stack, Path: binding.Path, Overridden: binding.Overridden, Pending: binding.Pending,
			ServiceSource: binding.ServiceSource, ExternalKey: binding.ExternalKey, ExternalName: binding.ExternalName,
		})
	}
	result := make([]types.StackSharedInput, 0, len(inputs))
	for _, input := range inputs {
		entry := types.StackSharedInput{Key: input.Key, Secret: input.Secret, Bindings: byKey[input.Key]}
		if !input.Secret {
			entry.Content = &input.Content
		}
		result = append(result, entry)
	}
	return result, nil
}

func (s *Service) SaveSharedInput(ctx context.Context, environmentID string, change types.StackSharedInputWrite) ([]types.StackSharedInput, error) {
	return s.saveSharedInput(ctx, environmentID, change, true)
}

func (s *Service) saveSharedInput(ctx context.Context, environmentID string, change types.StackSharedInputWrite, canUpdateServices bool) ([]types.StackSharedInput, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	environmentID = sourceScopeID(ctx, environmentID)
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	if !sharedInputKey.MatchString(change.Key) {
		return nil, badSharedInput("enter a valid shared input key")
	}
	if change.Secret {
		var keyErr error
		ctx, keyErr = s.clusterSOPS(ctx)
		if keyErr != nil {
			return nil, keyErr
		}
	}
	db := s.db.WithContext(ctx)
	input := stackSharedInput{EnvironmentID: environmentID, Key: change.Key}
	if err := db.Transaction(func(tx *gorm.DB) error {
		err := tx.Where("environment_id = ? AND key = ?", environmentID, change.Key).Take(&input).Error
		exists := err == nil
		if !exists && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if exists && input.Secret != change.Secret {
			return badSharedInput("create a new key to change the protection of a shared input")
		}
		input.Secret = change.Secret
		input.Content = change.Content
		if input.Secret {
			if _, err = s.protectSharedBytes(ctx, "secrets/input", change.Content); err != nil {
				return err
			}
			input.Content, err = crypto.Encrypt(change.Content)
			if err != nil {
				return err
			}
		}
		if !canUpdateServices {
			var serviceBindings int64
			bound := tx.Model(&stackInputBinding{}).
				Where("environment_id = ? AND input_key = ? AND service_source = ? AND overridden = ?", environmentID, input.Key, true, false)
			if countErr := bound.Count(&serviceBindings).Error; countErr != nil {
				return countErr
			}
			if serviceBindings > 0 {
				return common.Classify(common.ErrForbidden, errors.New("updating this input requires permission to edit the inheriting Swarm services"))
			}
		}
		if saveErr := tx.Save(&input).Error; saveErr != nil {
			return saveErr
		}
		return tx.Model(&stackInputBinding{}).Where("environment_id = ? AND input_key = ? AND overridden = ?", environmentID, input.Key, false).Update("pending", true).Error
	}); err != nil {
		return nil, err
	}

	var bindings []stackInputBinding
	if err := db.Where("environment_id = ? AND input_key = ? AND overridden = ? AND pending = ?", environmentID, input.Key, false, true).Find(&bindings).Error; err != nil {
		return nil, err
	}
	var failures []error
	for _, binding := range bindings {
		if err := s.materializeInput(ctx, binding, change.Content, input.Secret); err != nil {
			failures = append(failures, fmt.Errorf("%s / %s: %w", binding.Stack, binding.Path, err))
		}
	}
	if err := errors.Join(failures...); err != nil {
		return nil, fmt.Errorf("shared input saved with pending bundles; retry saving the input: %w", err)
	}
	return s.ListSharedInputs(ctx, environmentID)
}

func (s *Service) SaveInputBinding(ctx context.Context, environmentID, stack string, change types.StackInputBindingWrite) error {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return scopeErr
	}
	environmentID = sourceScopeID(ctx, environmentID)
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	stack = strings.TrimSpace(stack)
	store, err := s.sourceStore(ctx, environmentID)
	if err != nil {
		return err
	}
	if refreshErr := store.refresh(ctx); refreshErr != nil {
		return refreshErr
	}
	source, err := s.GetStackSource(ctx, environmentID, stack)
	if err != nil {
		return err
	}
	db := s.db.WithContext(ctx)
	var input stackSharedInput
	if readErr := db.Where("environment_id = ? AND key = ?", environmentID, change.Key).Take(&input).Error; readErr != nil {
		if errors.Is(readErr, gorm.ErrRecordNotFound) {
			return errdefs.ErrNotFound
		}
		return readErr
	}
	if change.Detach {
		query := stackBindings(db, environmentID, stack, independentServiceSource(ctx)).Where("input_key = ?", change.Key)
		if change.ExternalKey != "" {
			query = query.Where("external_key = ?", change.ExternalKey)
		} else {
			query = query.Where("path = ?", change.Path)
		}
		return query.Delete(&stackInputBinding{}).Error
	}

	externalName := ""
	switch {
	case change.ExternalKey != "":
		if change.Path != "" {
			return badSharedInput("select a backing file or an external Compose key")
		}
		externalName, err = externalInputName(source, change.ExternalKey, input.Secret)
		if err != nil {
			return err
		}
		change.Path = path.Join(inputDirectory(input.Secret), "external", externalName)
	case !validInputPath(change.Path):
		return badSharedInput("select a relative backing file under files/ or secrets/")
	case strings.HasPrefix(change.Path, path.Join(inputDirectory(input.Secret), "external")+"/"):
		return badSharedInput("the external directory is reserved for recovery files")
	}

	if strings.HasPrefix(change.Path, "secrets/") != input.Secret {
		return badSharedInput("shared secrets must use secrets/ and other inputs must use files/")
	}
	content := input.Content
	switch {
	case change.Override != nil:
		content = *change.Override
	case input.Secret:
		content, err = crypto.Decrypt(input.Content)
		if err != nil {
			return err
		}
	}
	binding := stackInputBinding{
		EnvironmentID: environmentID, Stack: stack, Path: change.Path,
		InputKey: change.Key, Overridden: change.Override != nil, Pending: true,
		ServiceSource: independentServiceSource(ctx), ExternalKey: change.ExternalKey, ExternalName: externalName,
	}
	// Record intent first so a failed write or push cannot silently deploy stale backing files.
	if saveErr := db.Omit("Input").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "environment_id"}, {Name: "stack"}, {Name: "path"}, {Name: "service_source"}},
		DoUpdates: clause.AssignmentColumns([]string{"input_key", "overridden", "pending", "external_key", "external_name"}),
	}).Create(&binding).Error; saveErr != nil {
		return saveErr
	}
	return s.materializeInput(ctx, binding, content, input.Secret)
}

func inputDirectory(secret bool) string {
	if secret {
		return "secrets"
	}
	return "files"
}

func externalInputName(source *types.SwarmStackSource, key string, secret bool) (string, error) {
	type definition struct {
		External *bool  `yaml:"external"`
		Name     string `yaml:"name"`
	}
	section := "configs"
	if secret {
		section = "secrets"
	}
	var selected definition
	for _, content := range []string{source.ComposeContent, source.OverrideContent} {
		var document map[string]yaml.Node
		if err := yaml.Unmarshal([]byte(content), &document); err != nil {
			return "", badSharedInput("save valid Compose before binding an external object")
		}
		node, exists := document[section]
		if !exists {
			continue
		}
		var definitions map[string]definition
		if err := node.Decode(&definitions); err != nil {
			return "", badSharedInput("save a valid external config or secret definition")
		}
		if next, ok := definitions[key]; ok {
			selected.Name = cmp.Or(next.Name, selected.Name)
			if next.External != nil {
				selected.External = next.External
			}
		}
	}
	name := cmp.Or(selected.Name, key)
	if selected.External == nil || !*selected.External || !sharedInputKey.MatchString(name) {
		return "", badSharedInput("select an external Compose config or secret with a literal Docker name")
	}
	return name, nil
}

func validInputPath(filename string) bool {
	return !strings.ContainsAny(filename, "\\\x00") && path.Clean(filename) == filename &&
		(strings.HasPrefix(filename, "files/") || strings.HasPrefix(filename, "secrets/"))
}

func (s *Service) protectSharedBytes(ctx context.Context, filename, content string) ([]byte, error) {
	ctx, err := s.clusterSOPS(ctx)
	if err != nil {
		return nil, err
	}
	data, err := libswarm.EncryptSourceSecret([]byte(content), filename, s.sopsRecipients(ctx))
	if err != nil {
		return nil, fmt.Errorf("protect shared input: %w", err)
	}
	return data, nil
}

func (s *Service) materializeInput(ctx context.Context, binding stackInputBinding, content string, secret bool) error {
	ctx = IndependentServiceSource(ctx, binding.ServiceSource)
	store, err := s.sourceStore(ctx, binding.EnvironmentID)
	if err != nil {
		return err
	}
	if refreshErr := store.refresh(ctx); refreshErr != nil {
		return refreshErr
	}
	// Resolve and validate the current saved bundle before writing to it.
	source, err := s.GetStackSource(ctx, binding.EnvironmentID, binding.Stack)
	if err != nil {
		return err
	}
	if binding.ExternalKey != "" {
		name, lookupErr := externalInputName(source, binding.ExternalKey, secret)
		if lookupErr != nil || name != binding.ExternalName {
			return badSharedInput("the external Compose reference changed; save its binding again")
		}
	}
	root, directory, err := s.resolveSwarmStackSourceDir(ctx, binding.EnvironmentID, binding.Stack)
	if err != nil {
		return err
	}
	data := []byte(content)
	if secret {
		data, err = s.protectSharedBytes(ctx, binding.Path, content)
		if err != nil {
			return err
		}
	}
	files := []projects.SyncFile{{RelativePath: binding.Path, Content: data}}
	if _, writeErr := projects.WriteSyncedDirectory(ctx, root, directory, files); writeErr != nil {
		return writeErr
	}
	if saveErr := store.save(ctx, directory, files); saveErr != nil {
		return saveErr
	}
	return stackBindings(s.db.WithContext(ctx), binding.EnvironmentID, binding.Stack, binding.ServiceSource).
		Where("path = ?", binding.Path).Update("pending", false).Error
}

func (s *Service) checkInputBindings(ctx context.Context, environmentID, stack string, previous *types.SwarmStackSource, files []types.SwarmSyncFile) error {
	if s.db == nil {
		return nil
	}
	var bindings []stackInputBinding
	if err := stackBindings(s.db.WithContext(ctx), sourceScopeID(ctx, environmentID), stack, independentServiceSource(ctx)).Find(&bindings).Error; err != nil {
		return err
	}
	for _, binding := range bindings {
		if binding.Pending {
			return badSharedInput("retry the pending shared input before saving or deploying this stack")
		}
		if previous == nil {
			continue
		}
		old := slices.IndexFunc(previous.Files, func(file types.SwarmSyncFile) bool { return file.RelativePath == binding.Path })
		next := slices.IndexFunc(files, func(file types.SwarmSyncFile) bool { return file.RelativePath == binding.Path })
		if old < 0 || next < 0 || !bytes.Equal(previous.Files[old].Content, files[next].Content) {
			return badSharedInput("edit bound files from Shared inputs to change the shared value or create a local override")
		}
	}
	return nil
}
