package browser

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"path"

	"github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/backupbrowser"
	"getarcane.dev/arcane/v3/pkg/volumes"
	"getarcane.dev/types/v3"
)

func (s *Service) PreviewFile(ctx context.Context, backupID, requestedPath string) (string, error) {
	file, err := backupbrowser.NormalizePath(requestedPath, false)
	if err != nil {
		return "", common.Classify(common.ErrBadRequest, err)
	}
	entry, err := s.deps.Run(ctx, backupID)
	if err != nil {
		return "", err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return "", err
	}
	if entry.Format == types.VolumeBackupFormatArchive {
		return s.previewArchiveFile(ctx, dockerClient, backupID, file)
	}
	repository, snapshotID, err := s.deps.Repository(ctx, dockerClient, entry)
	if err != nil {
		return "", err
	}
	password, err := s.deps.Password(ctx, dockerClient, repository)
	if err != nil {
		return "", err
	}
	content, err := s.deps.Engine.ReadSnapshotTextFile(ctx, dockerClient, repository, password, snapshotID, file)
	if err != nil {
		return "", common.Classify(common.ErrBadRequest, err)
	}
	return validateFileContents(content)
}

func (s *Service) previewArchiveFile(ctx context.Context, dockerClient *client.Client, backupID, file string) (string, error) {
	filename, err := s.deps.ArchiveFilename(backupID)
	if err != nil {
		return "", err
	}
	containerID, cleanup, err := s.deps.TempContainer(ctx, "/volume", true)
	if err != nil {
		return "", err
	}
	stream, _, err := volumes.DownloadFileFromContainer(ctx, dockerClient, containerID, path.Join("/volume", filename), cleanup)
	if err != nil {
		return "", err
	}
	defer func() { _ = stream.Close() }()
	uncompressed, err := gzip.NewReader(stream)
	if err != nil {
		return "", err
	}
	defer func() { _ = uncompressed.Close() }()
	return readArchiveEntry(uncompressed, file)
}

func readArchiveEntry(stream io.Reader, file string) (string, error) {
	archive := tar.NewReader(stream)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return "", common.Classify(common.ErrNotFound, errors.New("backup file is unavailable"))
		}
		if err != nil {
			return "", err
		}
		name, err := backupbrowser.NormalizePath(header.Name, false)
		if err != nil || name != file {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return "", common.Classify(common.ErrBadRequest, errors.New("only regular files can be previewed"))
		}
		if header.Size > backupbrowser.PreviewLimit {
			return "", common.Classify(common.ErrBadRequest, backupbrowser.ErrPreviewTooLarge)
		}
		content, err := io.ReadAll(archive)
		if err != nil {
			return "", err
		}
		return validateFileContents(string(content))
	}
}

func validateFileContents(content string) (string, error) {
	text, err := backupbrowser.PreviewText(content)
	if err != nil {
		return "", common.Classify(common.ErrBadRequest, err)
	}
	return text, nil
}
