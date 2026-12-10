package swarm

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	composegotypes "github.com/compose-spec/compose-go/v2/types"

	"kit.getarcane.app"

	"getarcane.dev/arcane/v3/pkg/projects"
)

type (
	namespace struct {
		name string
	}

	stackValidationHint struct {
		error
		message string
	}
)

const (
	resolveImageAlways      = "always"
	resolveImageChanged     = "changed"
	resolveImageNever       = "never"
	resourceTypeLabel       = "app.getarcane.swarm.resource.type"
	resourceNameLabel       = "app.getarcane.swarm.resource.name"
	resourceHashLabel       = "app.getarcane.swarm.resource.hash"
	legacyResourceTypeLabel = "io.getarcane.swarm.resource.type"
	resourceNameMaxHash     = 12
	resourceNameMaxLength   = 64
)

var (
	stackNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	ErrInvalidStack  = errors.New("invalid swarm stack")
)

func (n namespace) Scope(key string) string {
	return n.name + "_" + key
}

func (n namespace) Resolve(key, configuredName string) string {
	if name := strings.TrimSpace(configuredName); name != "" {
		return name
	}
	return n.Scope(key)
}

func mergeLabels(primary, secondary map[string]string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, primary)
	maps.Copy(out, secondary)
	return out
}

// ValidateStackName reports whether stackName is a valid Docker Swarm stack name.
func ValidateStackName(stackName string) error {
	switch {
	case stackName == "":
		return errors.New("stack name is required")
	case !stackNamePattern.MatchString(stackName):
		return fmt.Errorf("invalid stack name %q: use lowercase letters, numbers, hyphens, and underscores, starting with a letter or number", stackName)
	default:
		return nil
	}
}

// StackValidationHint returns operator guidance that contains no interpolated values.
func StackValidationHint(err error) string {
	if hint, ok := errors.AsType[*stackValidationHint](err); ok {
		return hint.message
	}
	return ""
}

func (e *stackValidationHint) Unwrap() error { return e.error }

func invalidStackCompose(err error) error {
	message := "The saved Compose is invalid. Check its service settings, resource references, and environment values."
	if errors.Is(err, projects.ErrUndefinedComposeNetwork) {
		message = "The saved Compose references an undeclared network. Check the service network key and its environment variables."
	}
	return invalidStackError(&stackValidationHint{error: err, message: message})
}

func invalidStackError(err error) error {
	if err == nil || errors.Is(err, ErrInvalidStack) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrInvalidStack, err)
}

func hashManagedFileResource(config composegotypes.FileObjectConfig, data []byte) string {
	if config.Driver == "" && config.TemplateDriver == "" && len(config.DriverOpts) == 0 {
		return kit.SHA256Hex(data)
	}

	hasher := sha256.New()
	_, _ = hasher.Write(data)
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(config.Driver))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(config.TemplateDriver))
	for _, key := range slices.Sorted(maps.Keys(config.DriverOpts)) {
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(key))
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(config.DriverOpts[key]))
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func managedResourceName(logicalName, hash string) string {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return logicalName
	}
	suffixLength := min(len(hash), resourceNameMaxHash)
	if len(logicalName)+1+suffixLength > resourceNameMaxLength {
		// Keep distinct logical names distinct even when their prefixes and data match.
		hash = kit.SHA256Hex(logicalName + "\x00" + hash)
		logicalName = logicalName[:resourceNameMaxLength-1-resourceNameMaxHash]
		suffixLength = resourceNameMaxHash
	}
	return fmt.Sprintf("%s_%s", logicalName, hash[:suffixLength])
}
