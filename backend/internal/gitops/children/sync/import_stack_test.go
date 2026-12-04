package sync

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"kit.getarcane.app/acfs"
)

func TestReadFlatStackBundle(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		target := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o700))
		require.NoError(t, os.WriteFile(target, []byte(data), 0o600))
	}
	write("stack/compose.yml", `name: example
services:
  app:
    image: busybox
    env_file:
      - ../inputs/runtime.env
      - path: missing.env
        required: false
    configs:
      - source: flags
        target: /flags
    secrets:
      - source: secret
        target: token
configs:
  flags:
    file: flags.txt
  shared:
    external: true
    name: shared-config
secrets:
  secret:
    file: ../inputs/token
`)
	write("inputs/runtime.env", "GO=1\n")
	write("stack/flags.txt", "flags")
	write("inputs/token", "fixture ciphertext")
	write("stack/.env", "IMAGE=busybox\n")
	source, err := readFlatStackBundle(t.Context(), acfs.Root{Path: dir}, "stack/compose.yml", 10, 8192)
	require.NoError(t, err)
	require.Equal(t, "compose/compose.yml", source.ComposePath)
	require.NotContains(t, source.ComposeContent, "name: example")
	require.Contains(t, source.ComposeContent, "../files/inputs/runtime.env")
	require.NotContains(t, source.ComposeContent, "missing.env")
	require.Contains(t, source.ComposeContent, "../files/stack/flags.txt")
	require.Contains(t, source.ComposeContent, "../secrets/inputs/token")
	require.Contains(t, source.ComposeContent, "name: shared-config")
	require.Contains(t, source.ComposeContent, "target: token")
	require.Len(t, source.Files, 3)
	require.Equal(t, "IMAGE=busybox\n", source.EnvContent)

	write("stack/compose.yml", "secrets: {secret: {file: ../../outside}}")
	_, err = readFlatStackBundle(t.Context(), acfs.Root{Path: dir}, "stack/compose.yml", 10, 8192)
	require.ErrorContains(t, err, "outside the repository")
}
