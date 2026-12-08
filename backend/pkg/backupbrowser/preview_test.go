package backupbrowser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreviewTextPreservesBytes(t *testing.T) {
	const content = "  leading spaces\ntrailing newline\n"
	result, err := PreviewText(content)
	require.NoError(t, err)
	require.Equal(t, content, result)
}

func TestPreviewTextRejectsBinaryAndOversizedFiles(t *testing.T) {
	for _, content := range []string{"binary\x00content", "bad utf-8\xff", strings.Repeat("a", PreviewLimit+1)} {
		_, err := PreviewText(content)
		require.Error(t, err)
	}
}
