package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"

	"kit.getarcane.app"

	"getarcane.dev/types/v3"
)

type (
	SystemRestoreSource struct {
		Run         *types.SystemBackupRun
		Archive     io.Reader
		RecoveryKey string
	}

	systemArchiveBuffer struct {
		bytes.Buffer
	}
)

const maxSystemGitArchiveSize = 95 << 20

func (archive *systemArchiveBuffer) Write(data []byte) (int, error) {
	if len(data) > maxSystemGitArchiveSize-archive.Len() {
		return 0, errors.New("compressed system backup exceeds the 95 MiB Git file limit")
	}
	return archive.Buffer.Write(data)
}

func EncryptSystemDatabase(ctx context.Context, db *sql.DB, recoveryKey string) ([]byte, error) {
	recipient, err := age.NewScryptRecipient(recoveryKey)
	if err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp("", "hivemind-system-backup-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	filename := filepath.Join(stage, "system.db")
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", filename); err != nil {
		return nil, fmt.Errorf("snapshot system database: %w", err)
	}
	snapshot, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = snapshot.Close() }()
	var encrypted systemArchiveBuffer
	writer, err := age.Encrypt(&encrypted, recipient)
	if err != nil {
		return nil, err
	}
	compressed := gzip.NewWriter(writer)
	if _, err = io.Copy(compressed, snapshot); err != nil {
		return nil, err
	}
	if closeErr := errors.Join(compressed.Close(), writer.Close()); closeErr != nil {
		return nil, closeErr
	}
	return encrypted.Bytes(), nil
}

func SystemDatabasePath(databaseURL string) (string, error) {
	if !strings.HasPrefix(databaseURL, "file:") {
		return "", errors.New("a Git system backup requires a persistent SQLite database")
	}
	dsn, err := ParseSQLiteConnectionString(databaseURL)
	if err != nil {
		return "", err
	}
	path, err := kit.SQLitePathFromDSN(dsn)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	if path == "" || path == ":memory:" || parsed.Query().Get("mode") == "memory" {
		return "", errors.New("a Git system backup requires a persistent SQLite database")
	}
	return filepath.Abs(path)
}

func sqliteFileURL(path, mode string) string {
	return (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode}).String()
}

func StageSystemRestore(ctx context.Context, databaseURL string, source SystemRestoreSource) error {
	path, err := SystemDatabasePath(databaseURL)
	if err != nil {
		return err
	}
	identity, err := age.NewScryptIdentity(source.RecoveryKey)
	if err != nil {
		return err
	}
	identity.SetMaxWorkFactor(22)
	reader, err := age.Decrypt(io.LimitReader(source.Archive, maxSystemGitArchiveSize+1), identity)
	if err != nil {
		return fmt.Errorf("decrypt system backup: %w", err)
	}
	archive, err := gzip.NewReader(reader)
	if err != nil {
		return fmt.Errorf("decompress system backup: %w", err)
	}
	defer func() { _ = archive.Close() }()
	if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o700); mkdirErr != nil {
		return mkdirErr
	}
	stage, err := os.CreateTemp(filepath.Dir(path), ".system-restore-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(stage.Name()) }()
	_, copyErr := io.Copy(stage, archive)
	if err = errors.Join(copyErr, stage.Sync(), stage.Close()); err != nil {
		return fmt.Errorf("stage restored system database: %w", err)
	}
	if validationErr := validateSystemRestore(ctx, stage.Name(), source.Run); validationErr != nil {
		return validationErr
	}
	if err = os.Link(stage.Name(), path+".restore-pending"); errors.Is(err, os.ErrExist) {
		return errors.New("a system restore is already staged for the next manager restart")
	}
	return err
}

func validateSystemRestore(ctx context.Context, path string, run *types.SystemBackupRun) (err error) {
	dsn := sqliteFileURL(path, "ro") + "&immutable=1"
	if run != nil {
		dsn = sqliteFileURL(path, "rw")
	}
	check, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, check.Close()) }()
	var integrity string
	if err = check.QueryRowContext(ctx, "PRAGMA integrity_check(1)").Scan(&integrity); err != nil {
		return fmt.Errorf("validate restored HiveMind database: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("restored system database failed integrity check: %s", integrity)
	}
	if err = check.QueryRowContext(ctx, "SELECT name FROM sqlite_schema WHERE type = 'table' AND name = 'goose_db_version'").Scan(new(string)); err != nil {
		return fmt.Errorf("validate restored HiveMind database schema: %w", err)
	}
	if run != nil {
		// The job was still running when it captured the database. Preserve its known Git result in the restored history.
		_, err = check.ExecContext(ctx, "UPDATE system_backup_runs SET status = ?, git_commit = ?, size = ?, error = '' WHERE id = ? AND destination = ?",
			types.SystemBackupStatusSucceeded, run.GitCommit, run.Size, run.ID, types.SystemBackupDestinationGit)
		if err != nil {
			return fmt.Errorf("record restored Git backup in history: %w", err)
		}
	}
	return nil
}

// ApplySystemRestore runs before the manager opens SQLite.
func ApplySystemRestore(ctx context.Context, databaseURL string) (bool, error) {
	path, err := SystemDatabasePath(databaseURL)
	if err != nil {
		return false, err
	}
	pending := path + ".restore-pending"
	if _, err = os.Stat(pending); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = os.Stat(path); err == nil {
		if preserveErr := preserveSystemDatabase(ctx, path); preserveErr != nil {
			return false, preserveErr
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err = os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			return false, fmt.Errorf("restore requires the SQLite sidecar %s to be closed and cleared", suffix)
		}
	}
	return true, os.Rename(pending, path)
}

func preserveSystemDatabase(ctx context.Context, path string) error {
	current, err := sql.Open("sqlite", sqliteFileURL(path, "rw"))
	if err != nil {
		return err
	}
	var busy, logFrames, checkpointed int
	err = current.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed)
	if checkpointErr := errors.Join(err, current.Close()); checkpointErr != nil {
		return checkpointErr
	}
	if busy != 0 {
		return errors.New("SQLite is in use; stop the manager before applying a system restore")
	}
	// The hard link keeps the old database intact across the atomic replacement.
	previous := path + ".pre-restore"
	next := previous + ".tmp"
	if err = os.Remove(next); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if linkErr := os.Link(path, next); linkErr != nil {
		return linkErr
	}
	return os.Rename(next, previous)
}
