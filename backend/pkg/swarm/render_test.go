package swarm

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/types/v3"
)

func TestSavedStackValidationHints(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, compose, env, workingDir, hint string
	}{
		{
			name: "undeclared network",
			compose: "services:\n  web:\n    image: busybox:1.37\n    networks: ['${OVERLAY}']\n" +
				"networks:\n  underscore_key:\n    external: true\n",
			env: "OVERLAY=external-name\n", workingDir: filepath.Join(root, "compose"),
			hint: "undeclared network",
		},
		{
			name: "config outside legacy bundle",
			compose: "services:\n  web:\n    image: busybox:1.37\n    configs: [settings]\n" +
				"configs:\n  settings:\n    file: ../files/settings.yml\n",
			workingDir: root, hint: "path leaves the bundle",
		},
		{
			name: "missing config",
			compose: "services:\n  web:\n    image: busybox:1.37\n    configs: [settings]\n" +
				"configs:\n  settings:\n    file: ../files/settings.yml\n",
			workingDir: filepath.Join(root, "compose"), hint: "missing from the saved bundle",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := RenderStackConfig(t.Context(), StackRenderOptions{
				Name: "demo", ComposeContent: tc.compose, EnvContent: tc.env,
				WorkingDir: tc.workingDir, BundleRoot: root,
			})
			require.ErrorIs(t, err, ErrInvalidStack)
			require.Contains(t, StackValidationHint(err), tc.hint)
			require.NotContains(t, StackValidationHint(err), "external-name")

			_, protectedErr := RenderStackConfig(t.Context(), StackRenderOptions{
				Name: "demo", ComposeContent: tc.compose, EnvContent: tc.env,
				WorkingDir: tc.workingDir, BundleRoot: root,
				SharedVariables: []types.EnvVariable{{Key: "SECRET_TOKEN", Value: "fixture-private-value", IsSecret: true}},
			})
			require.ErrorIs(t, protectedErr, ErrInvalidStack)
			require.Contains(t, StackValidationHint(protectedErr), tc.hint)
			require.NotContains(t, protectedErr.Error(), "fixture-private-value")
			require.NotContains(t, protectedErr.Error(), "external-name")
		})
	}
}
