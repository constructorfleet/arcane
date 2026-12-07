package project

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProjectImportProtectsVariableBackedInputs(t *testing.T) {
	files := map[string][]byte{
		"compose.yaml":  []byte("secrets:\n  token:\n    file: ${TOKEN_PATH}\n"),
		"private/token": []byte("fixture input"),
		".env":          []byte("TOKEN_PATH=private/token\n"),
	}
	protected, err := projectUploadProtection(files, []string{"compose.yaml"}, map[string]string{"TOKEN_PATH": "private/token"})
	require.NoError(t, err)
	require.True(t, protected["private/token"])

	delete(files, ".env")
	_, err = projectUploadProtection(files, []string{"compose.yaml"}, nil)
	require.ErrorContains(t, err, "cannot resolve a protected project file path")
}
