package browser

import (
	"archive/tar"
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadArchiveEntry(t *testing.T) {
	const text = "  selected file\n"
	var contents bytes.Buffer
	archive := tar.NewWriter(&contents)
	require.NoError(t, archive.WriteHeader(&tar.Header{Name: "./config/selected.txt", Mode: 0o600, Size: int64(len(text)), Typeflag: tar.TypeReg}))
	_, err := archive.Write([]byte(text))
	require.NoError(t, err)
	require.NoError(t, archive.WriteHeader(&tar.Header{Name: "./config/link", Typeflag: tar.TypeSymlink, Linkname: "selected.txt"}))
	require.NoError(t, archive.Close())

	preview, err := readArchiveEntry(bytes.NewReader(contents.Bytes()), "config/selected.txt")
	require.NoError(t, err)
	require.Equal(t, text, preview)
	_, err = readArchiveEntry(bytes.NewReader(contents.Bytes()), "config/link")
	require.ErrorContains(t, err, "only regular files")
	_, err = readArchiveEntry(bytes.NewReader(contents.Bytes()), "config/missing.txt")
	require.ErrorContains(t, err, "backup file is unavailable")
}
