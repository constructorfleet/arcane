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
		"two/compose.yml":             "services: {worker: {image: busybox}}",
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
	files, err := discoverComposeFiles(t.Context(), root)
	require.NoError(t, err)
	require.Len(t, files, 3)
	require.Equal(t, "one/compose/compose.yaml", files[0].Path)
	require.Equal(t, "project/docker-compose.yaml", files[1].Path)
	require.Equal(t, "two/compose.yml", files[2].Path)
}
