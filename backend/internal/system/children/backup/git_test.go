package backup

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/types/v3"
)

func TestControlPlaneSystemGitBackupAndRestore(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "arcane.db")
	dsn := "file:" + dbPath
	db, err := database.Initialize(ctx, dsn, database.MigrationOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	sqlDB, err := db.DB.DB()
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE backup_probe (value text NOT NULL)").Error)
	require.NoError(t, db.Exec("INSERT INTO backup_probe VALUES ('original')").Error)
	require.NoError(t, db.Exec("CREATE TABLE large_probe (data blob NOT NULL)").Error)
	require.NoError(t, db.Exec("INSERT INTO large_probe VALUES (zeroblob(155000000))").Error)
	require.NoError(t, db.Exec("INSERT INTO system_backup_runs (id, created_at, status, trigger, destination) VALUES ('qa-run', CURRENT_TIMESTAMP, 'running', 'manual', 'git')").Error)

	for _, name := range []string{"projects", "sources", "volumes"} {
		require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name, "probe"), []byte("keep current"), 0o600))
	}

	cfg := &config.Config{ControlPlane: true, DatabaseURL: dsn}
	service := &Service{config: cfg, sqlDB: func() (*sql.DB, error) { return sqlDB, nil }}
	require.NoError(t, service.backupDestinationError(types.SystemBackupDestinationGit))
	require.Error(t, service.backupDestinationError(types.SystemBackupDestinationLocal))
	const key = "private recovery passphrase"
	encrypted, err := service.createGitBackupPayload(ctx, key)
	require.NoError(t, err)
	require.Less(t, len(encrypted), 1<<20)
	require.NotContains(t, string(encrypted), "SQLite format")
	require.NotContains(t, string(encrypted), "keep current")
	require.NoError(t, db.Exec("UPDATE backup_probe SET value = 'changed'").Error)

	require.Error(t, database.StageSystemRestore(ctx, dsn, database.SystemRestoreSource{Archive: bytes.NewReader(encrypted), RecoveryKey: "wrong key"}))
	require.NoError(t, database.StageSystemRestore(ctx, dsn, database.SystemRestoreSource{
		Archive: bytes.NewReader(encrypted), RecoveryKey: key,
		Run: &types.SystemBackupRun{ID: "qa-run", GitCommit: "published", Size: int64(len(encrypted))},
	}))
	var live string
	require.NoError(t, db.Raw("SELECT value FROM backup_probe").Scan(&live).Error)
	require.Equal(t, "changed", live)
	require.NoError(t, db.Close())

	applied, err := database.ApplySystemRestore(ctx, dsn)
	require.NoError(t, err)
	require.True(t, applied)
	applied, err = database.ApplySystemRestore(ctx, dsn)
	require.NoError(t, err)
	require.False(t, applied)

	restored, err := database.Initialize(ctx, dsn, database.MigrationOptions{})
	require.NoError(t, err)
	defer func() { require.NoError(t, restored.Close()) }()
	require.NoError(t, restored.Raw("SELECT value FROM backup_probe").Scan(&live).Error)
	require.Equal(t, "original", live)
	var size int
	require.NoError(t, restored.Raw("SELECT length(data) FROM large_probe").Scan(&size).Error)
	require.Equal(t, 155000000, size)
	var status string
	require.NoError(t, restored.Raw("SELECT status FROM system_backup_runs WHERE id = 'qa-run'").Scan(&status).Error)
	require.Equal(t, types.SystemBackupStatusSucceeded, status)
	for _, name := range []string{"projects", "sources", "volumes"} {
		value, readErr := os.ReadFile(filepath.Join(dir, name, "probe"))
		require.NoError(t, readErr)
		require.Equal(t, "keep current", string(value))
	}
}
