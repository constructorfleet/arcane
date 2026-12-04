package project

import (
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

func TestComposeImportOptionsPreserveFlatAndSwarmCDPaths(t *testing.T) {
	const compose = "services:\n  app:\n    image: busybox\n"
	files := []projects.SyncFile{
		{RelativePath: "compose.yaml", Content: []byte(compose)},
		{RelativePath: ".env", Content: []byte("EXAMPLE=value\n")},
		{RelativePath: "script", Content: []byte("#!/bin/sh\n"), Executable: true},
	}
	flat, err := ComposeImportOptions("demo", "compose.yaml", files, types.Actor{})
	require.NoError(t, err)
	require.Equal(t, compose, flat.ComposeContent)
	require.Equal(t, "EXAMPLE=value\n", *flat.EnvContent)
	require.True(t, flat.ExecutableUploads[0])
	require.Equal(t, "script", flat.Manifest.FileChanges[0].RelativePath)

	files[0].RelativePath = types.SwarmCDComposePath
	nested, err := ComposeImportOptions("demo", types.SwarmCDComposePath, files, types.Actor{})
	require.NoError(t, err)
	require.Contains(t, nested.ComposeContent, types.SwarmCDComposePath)
	require.Equal(t, types.SwarmCDComposePath, nested.Manifest.FileChanges[0].RelativePath)
	require.Equal(t, compose, string(nested.Uploads[0]))
}

func TestObservedComposePathsStayInsideRecordedDirectory(t *testing.T) {
	entry, override, err := observedComposeFilePaths("/srv/project", "/srv/project/compose.yaml,/srv/project/override.yaml")
	require.NoError(t, err)
	require.Equal(t, "compose.yaml", entry)
	require.Equal(t, "override.yaml", override)
	_, _, err = observedComposeFilePaths("/srv/project", "/srv/other/compose.yaml")
	require.Error(t, err)
}
