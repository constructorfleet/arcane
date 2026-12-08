package gitrepo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiscoverComposeFiles(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"one/compose/compose.yaml":    "services: {web: {image: busybox}}",
		"two/compose.yml":             "services: {worker: {image: busybox}, jobs: {image: alpine}}",
		"project/docker-compose.yaml": "include: [another.yaml]",
		"misc/compose.yaml":           "name: unrelated",
		".git/compose.yaml":           "services: {ignored: {image: busybox}}",
		"one/compose.override.yml":    "services: {web: {image: alpine}}",
	} {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}
	require.NoError(t, os.Symlink(filepath.Join(root, "two", "compose.yml"), filepath.Join(root, "compose.yaml")))
	files, err := discoverComposeFiles(t.Context(), root, "")
	require.NoError(t, err)
	require.Len(t, files, 3)
	require.Equal(t, "one/compose/compose.yaml", files[0].Path)
	require.Equal(t, "project/docker-compose.yaml", files[1].Path)
	require.Equal(t, "two/compose.yml", files[2].Path)
	require.Equal(t, new(1), files[0].ComposeServiceCount)
	require.Nil(t, files[1].ComposeServiceCount)
	require.Equal(t, new(2), files[2].ComposeServiceCount)
}

func TestDiscoverImportCandidates(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"stacks/swarmcd/compose/compose.yml":   "services: {app: {image: busybox}}\nsecrets: {token: {file: ../secrets/token}}",
		"stacks/swarmcd/secrets/token":         "sops encrypted fixture",
		"legacy-stack/compose/compose.yml":     "version: '3.8'\nservices: {app: {image: busybox}}",
		"modern-stack/compose/compose.yaml":    "services: {app: {image: busybox}}",
		"named-stack/stack.yml":                "version: '3.8'\nservices: {app: {image: busybox}}",
		"projects/nested/compose/compose.yml":  "services: {app: {image: busybox}}",
		"flat/compose.yml":                     "version: '3.8'\nservices: {app: {image: busybox, deploy: {replicas: '${REPLICAS}'}}}\nconfigs: {settings: {file: ../shared/settings.txt}}",
		"flat/.env":                            "REPLICAS=2\n",
		"shared/settings.txt":                  "config fixture",
		"missing/compose.yml":                  "services: {app: {image: busybox}}\nconfigs: {settings: {file: missing.txt}}",
		"old/compose.yml":                      "version: '2.4'\nservices: {app: {image: busybox}}",
		"devices/compose.yml":                  "services: {app: {image: busybox, devices: [/dev/apex_0:/dev/apex_0]}}",
		"broken/compose.yml":                   "services: {app: {image: [busybox]}}",
		"escaping/compose.yml":                 "services: {app: {image: busybox}}\nsecrets: {token: {file: ../../outside}}",
		"services/modern/compose.yml":          "services: {app: {image: busybox, oom_score_adj: 100, security_opt: [no-new-privileges=true]}}",
		"services/app/compose.yml":             "services: {app: {image: busybox}}",
		"services/extra/compose.yml":           "services: {app: {image: busybox}}",
		"services/extra/compose.override.yml":  "services: {worker: {image: busybox}}",
		"projects/web/compose.yml":             "services: {web: {image: busybox}}",
		"projects/local-include/compose.yml":   "include: [extra.yml]",
		"projects/local-include/extra.yml":     "services: {web: {image: busybox}}",
		"projects/missing-include/compose.yml": "include: [extra.yml]",
		"compose.yml":                          "services: {app: {image: busybox}}",
	} {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}
	checks := map[string][]string{
		"stack":   {"flat/compose.yml", "legacy-stack/compose/compose.yml", "modern-stack/compose/compose.yaml", "named-stack/stack.yml", "stacks/swarmcd/compose/compose.yml"},
		"service": {},
		"project": {"compose.yml", "devices/compose.yml", "old/compose.yml", "projects/local-include/compose.yml", "projects/nested/compose/compose.yml", "projects/web/compose.yml"},
	}
	for kind, expected := range checks {
		t.Run(kind, func(t *testing.T) {
			files, err := discoverComposeFiles(t.Context(), root, kind)
			require.NoError(t, err)
			var paths []string
			for _, file := range files {
				paths = append(paths, file.Path)
			}
			require.ElementsMatch(t, expected, paths)
		})
	}
}

func TestProjectRepositoryDiscoveryUsesComposeIncludeEnvironment(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"projects/scoped/compose.yml": `include:
  - path: [source/app.yml, overrides/extra.yml]
    project_directory: runtime
    env_file: [parameters/defaults.env, parameters/extra.env]
  - path: sibling/compose-part.yml
`,
		"projects/scoped/.env":                     "RUN_ENV=chosen.env\n",
		"projects/scoped/parameters/defaults.env":  "RUN_ENV=wrong.env\nPREFIX=shared\n",
		"projects/scoped/parameters/extra.env":     "EXTRA_ENV=${PREFIX}.env\n",
		"projects/scoped/source/app.yml":           "services: {app: {image: busybox, env_file: ['${RUN_ENV:?}']}}\n",
		"projects/scoped/overrides/extra.yml":      "services: {app: {env_file: ['${EXTRA_ENV:?}']}}\n",
		"projects/scoped/runtime/chosen.env":       "RUN=1\n",
		"projects/scoped/runtime/shared.env":       "EXTRA=1\n",
		"projects/scoped/sibling/.env":             "EXTRA_ENV=sibling.env\n",
		"projects/scoped/sibling/sibling.env":      "SIBLING=1\n",
		"projects/scoped/sibling/compose-part.yml": "services: {sibling: {image: busybox, env_file: ['${EXTRA_ENV:?}']}}\n",
		"projects/escape/compose.yml":              "include: [nested/compose-part.yml]\n",
		"projects/escape/nested/.env":              "BACKING=../../scoped/runtime/chosen.env\n",
		"projects/escape/nested/compose-part.yml":  "services: {app: {image: busybox, env_file: ['${BACKING:?}']}}\n",
	}
	for name, content := range files {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}

	candidates, err := discoverComposeFiles(t.Context(), root, "project")
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, "projects/scoped/compose.yml", candidates[0].Path)
}
