package gitops

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/go-git/go-billy/v5/osfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/plumbing/transport/server"
	"github.com/libtnb/sqlite"
	mobyclient "github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/activity"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/internal/event"
	"getarcane.dev/arcane/v3/internal/gitops/children/backup"
	"getarcane.dev/arcane/v3/internal/gitrepo"
	"getarcane.dev/arcane/v3/internal/imageupdate"
	projectpkg "getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/internal/registry"
	"getarcane.dev/arcane/v3/internal/scheduler/entityjobs"
	"getarcane.dev/arcane/v3/internal/scheduler/flow/flowtest"
	"getarcane.dev/arcane/v3/internal/scheduler/runs"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/internal/swarm"
	activitylib "getarcane.dev/arcane/v3/pkg/activity"
	francistest "getarcane.dev/arcane/v3/pkg/francis/testing"
	"getarcane.dev/arcane/v3/pkg/gitutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type (
	gitOpsSyncTestScheduler struct {
		submitted []types.SchedulerRequest
		added     []string
		removed   []string
	}

	backupTestEnv struct {
		service     *GitOpsSyncService
		db          *database.DB
		scheduler   *gitOpsBackupTestScheduler
		project     *projectpkg.Project
		remote      *git.Client
		projectsDir string
		projectPath string
		repoURL     string
	}

	gitOpsBackupTestScheduler struct {
		jobs      map[string]types.SchedulerJob
		submitted []types.SchedulerRequest
		mu        sync.Mutex
	}

	projectImportTestTransport struct {
		t       *testing.T
		request types.GitComposeSourceImportRequest
		calls   []string
	}
)

var installBackupTestTransportOnce sync.Once

func newGitOpsTestDockerService(t *testing.T, settingsService *settings.SettingsService) *dockerInternal.DockerClientService {
	t.Helper()
	cli, err := mobyclient.New(mobyclient.WithHost("tcp://127.0.0.1:1"), mobyclient.WithAPIVersion("1.41"))
	require.NoError(t, err)
	return dockerInternal.NewDockerClientService(t.Context(), nil, settingsService, dockerInternal.ClientOptions{}).WithClient(cli)
}

func loadTestConfig(t testing.TB) *config.Config {
	t.Helper()
	cfg, err := config.Load()
	require.NoError(t, err)
	return cfg
}

func setupGitOpsProjectTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&projectpkg.Project{}, &settings.SettingVariable{}, &imageupdate.ImageUpdateRecord{}, &event.Event{}))
	return &database.DB{DB: db}
}

func newGitOpsSettingsServiceForTest(t testing.TB, ctx context.Context, db *database.DB) (*settings.SettingsService, error) {
	t.Helper()
	settingsEnv, err := settings.LoadEnv()
	require.NoError(t, err)
	service, err := settings.NewSettingsService(settings.SettingsServiceParams{
		Ctx:    ctx,
		DB:     db,
		Config: &config.Config{},
		Env:    settingsEnv,
	})
	if err == nil {
		t.Cleanup(func() { require.NoError(t, service.Stop(context.WithoutCancel(t.Context()))) })
	}
	return service, err
}

func newGitOpsAdmissionGateForTest(t testing.TB) *runs.Admission {
	t.Helper()
	runtime := francistest.New(t)
	gate := runs.NewAdmission(runtime.Service(), t.Name())
	require.NoError(t, gate.Register(runtime))
	francistest.Start(t, runtime)
	return gate
}

func setupGitOpsSyncDirectoryTestService(t *testing.T, scheduler types.DynamicScheduler, gate *runs.Admission) (*GitOpsSyncService, *database.DB, string) {
	t.Helper()

	ctx := t.Context()
	db := setupGitOpsProjectTestDB(t)
	require.NoError(t, db.AutoMigrate(&projectpkg.GitOpsSync{}))

	settingsService, err := newGitOpsSettingsServiceForTest(t, ctx, db)
	require.NoError(t, err)

	projectsDir := t.TempDir()
	require.NoError(t, settingsService.UpdateSetting(ctx, "projectsDirectory", projectsDir))

	eventService := event.NewEventService(db, loadTestConfig(t), nil)
	projectService := projectpkg.NewProjectService(projectpkg.ProjectServiceParams{
		DB:              db,
		SettingsService: settingsService,
		EventService:    eventService,
		DockerService:   newGitOpsTestDockerService(t, settingsService),
		Config:          loadTestConfig(t),
	})

	return NewGitOpsSyncService(GitOpsSyncServiceParams{
		DB:              db,
		ProjectService:  projectService,
		EventService:    eventService,
		SettingsService: settingsService,
		Ctx:             t.Context(),
		Scheduler:       scheduler,
		Admission:       gate,
	}), db, projectsDir
}

func TestGitOpsSyncService_GetSyncByID_ReturnsNotFoundError(t *testing.T) {
	ctx := t.Context()
	svc, _, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)

	_, err := svc.GetSyncByID(ctx, "0", "missing-sync")

	require.ErrorIs(t, err, common.ErrNotFound)
}

func TestGitOpsSyncService_CleanupOrphanedSyncsOnStartup_DeletesOnlyOrphans(t *testing.T) {
	ctx := t.Context()
	svc, db, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)
	require.NoError(t, db.AutoMigrate(&environment.Environment{}))

	require.NoError(t, db.Create(&environment.Environment{
		ID:   "env-live",
		Name: "Live",
	}).Error)
	orphanSyncID := "sync-orphan"
	liveSyncID := "sync-live"
	require.NoError(t, db.Create(&projectpkg.GitOpsSync{
		ID:            orphanSyncID,
		Name:          "orphan",
		EnvironmentID: "env-missing",
		RepositoryID:  "repo-1",
		ComposePath:   "compose.yml",
		ProjectName:   "orphan",
		SyncInterval:  15,
	}).Error)
	require.NoError(t, db.Create(&projectpkg.GitOpsSync{
		ID:            liveSyncID,
		Name:          "live",
		EnvironmentID: "env-live",
		RepositoryID:  "repo-1",
		ComposePath:   "compose.yml",
		ProjectName:   "live",
		SyncInterval:  15,
	}).Error)
	require.NoError(t, db.Create(&projectpkg.Project{
		ID:              "project-orphan",
		Name:            "orphan",
		Path:            "/tmp/orphan",
		Status:          projectpkg.ProjectStatusStopped,
		GitOpsManagedBy: &orphanSyncID,
	}).Error)

	require.NoError(t, svc.CleanupOrphanedSyncsOnStartup(ctx))

	var orphanCount int64
	require.NoError(t, db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", orphanSyncID).Count(&orphanCount).Error)
	require.Zero(t, orphanCount)

	var liveCount int64
	require.NoError(t, db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", liveSyncID).Count(&liveCount).Error)
	require.EqualValues(t, 1, liveCount)

	var project projectpkg.Project
	require.NoError(t, db.First(&project, "id = ?", "project-orphan").Error)
	require.Nil(t, project.GitOpsManagedBy)
}

func TestGitOpsSyncService_RegisterAutoSyncJobsOnStartup_SkipsOrphans(t *testing.T) {
	ctx := t.Context()
	scheduler := &gitOpsSyncTestScheduler{}
	svc, db, _ := setupGitOpsSyncDirectoryTestService(t, scheduler, newGitOpsAdmissionGateForTest(t))
	require.NoError(t, db.AutoMigrate(&environment.Environment{}))

	require.NoError(t, db.Create(&environment.Environment{
		ID:   "env-live",
		Name: "Live",
	}).Error)
	require.NoError(t, db.Create(&projectpkg.GitOpsSync{
		ID:            "sync-orphan",
		Name:          "orphan",
		EnvironmentID: "env-missing",
		RepositoryID:  "repo-1",
		ComposePath:   "compose.yml",
		ProjectName:   "orphan",
		Mode:          types.GitOpsSyncModeBackup,
		AutoSync:      true,
		SyncInterval:  15,
	}).Error)
	now := time.Now()
	require.NoError(t, db.Create(&projectpkg.GitOpsSync{
		ID:            "sync-live",
		Name:          "live",
		EnvironmentID: "env-live",
		RepositoryID:  "repo-1",
		ComposePath:   "compose.yml",
		ProjectName:   "live",
		Mode:          types.GitOpsSyncModeBackup,
		AutoSync:      true,
		SyncInterval:  15,
		LastSyncAt:    &now,
	}).Error)

	svc.RegisterAutoSyncJobsOnStartup(ctx)

	require.Equal(t, []string{entityjobs.GitOpsSyncJobPrefix + "sync-live"}, scheduler.added)
	require.Empty(t, scheduler.removed)
}

func TestGitOpsSyncService_DeleteSync_DeletesStaleProjectReference(t *testing.T) {
	ctx := t.Context()
	svc, db, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)
	missingProjectID := "missing-project"

	syncRecord := &projectpkg.GitOpsSync{
		ID:            "sync-delete-stale-project",
		Name:          "demo-sync",
		EnvironmentID: "0",
		RepositoryID:  "repo-1",
		ComposePath:   "apps/demo/docker-compose.yaml",
		ProjectName:   "demo-project",
		ProjectID:     &missingProjectID,
		SyncInterval:  60,
	}
	require.NoError(t, db.Create(syncRecord).Error)

	require.NoError(t, svc.DeleteSync(ctx, "0", syncRecord.ID, SyncDelete{}))

	var count int64
	require.NoError(t, db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", syncRecord.ID).Count(&count).Error)
	assert.Zero(t, count)
}

func TestGitOpsSyncService_DeleteSync_SucceedsWhenEnvironmentMismatched(t *testing.T) {
	ctx := t.Context()
	scheduler := &gitOpsSyncTestScheduler{}
	svc, db, _ := setupGitOpsSyncDirectoryTestService(t, scheduler, newGitOpsAdmissionGateForTest(t))

	syncRecord := &projectpkg.GitOpsSync{
		ID:            "sync-env-mismatch",
		Name:          "corrupt-sync",
		EnvironmentID: "5",
		ProjectName:   "demo-project",
		SyncInterval:  60,
	}
	require.NoError(t, db.Create(syncRecord).Error)

	require.NoError(t, svc.DeleteSync(ctx, "0", syncRecord.ID, SyncDelete{}))

	var count int64
	require.NoError(t, db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", syncRecord.ID).Count(&count).Error)
	assert.Zero(t, count)
	assert.Contains(t, scheduler.removed, entityjobs.GitOpsSyncJobPrefix+syncRecord.ID)
}

func TestGitOpsSyncService_DeleteSync_ClearsOrphanedManagedFlag(t *testing.T) {
	ctx := t.Context()
	svc, db, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)

	syncID := "sync-orphan-flag"
	syncRecord := &projectpkg.GitOpsSync{
		ID:            syncID,
		Name:          "demo-sync",
		EnvironmentID: "0",
		ProjectName:   "demo-project",
		SyncInterval:  60,
	}
	require.NoError(t, db.Create(syncRecord).Error)

	managed := &projectpkg.Project{
		ID:              "proj-managed",
		Name:            "managed",
		Path:            filepath.Join(t.TempDir(), "managed"),
		GitOpsManagedBy: &syncID,
	}
	require.NoError(t, db.Create(managed).Error)

	require.NoError(t, svc.DeleteSync(ctx, "0", syncID, SyncDelete{}))

	var got projectpkg.Project
	require.NoError(t, db.Where("id = ?", managed.ID).First(&got).Error)
	assert.Nil(t, got.GitOpsManagedBy)
}

func TestGitOpsSyncWorkflow_UnregistersMissingSync(t *testing.T) {
	ctx := t.Context()
	scheduler := &gitOpsSyncTestScheduler{}
	svc, db, _ := setupGitOpsSyncDirectoryTestService(t, scheduler, newGitOpsAdmissionGateForTest(t))
	require.NoError(t, db.AutoMigrate(&activity.Activity{}, &activity.ActivityMessage{}))
	harness := flowtest.New(t, activity.NewActivityService(db, nil))
	require.NoError(t, svc.RegisterWorkflows(harness.Engine))
	harness.Start(t)
	flowtest.AssertDefinitions(t, harness)

	outcome, err := harness.Engine.Run(ctx, svc.syncWorkflow, syncTarget{EnvironmentID: "0", SyncID: "ghost-sync"}, activitylib.StartRequest{}, nil)
	require.NoError(t, err)
	assert.Equal(t, types.RunStatusSkipped, outcome.Status)
	assert.Contains(t, scheduler.removed, entityjobs.GitOpsSyncJobPrefix+"ghost-sync")
}

func TestGitOpsSyncService_CleanupLeakedScratchDirsOnStartup_RemovesOrphans(t *testing.T) {
	ctx := t.Context()
	svc, _, projectsDir := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)

	mkdir := func(name string) string {
		p := filepath.Join(projectsDir, name)
		require.NoError(t, os.MkdirAll(p, 0o755))
		return p
	}
	scratch := []string{
		mkdir(".gitops-sync-stage-1219810203"),
		mkdir(".gitops-backup-456"),
		mkdir("Makerra.gitops-backup-1780656786384743013"),
	}
	realProject := mkdir("app")
	require.NoError(t, os.WriteFile(filepath.Join(realProject, "compose.yaml"), []byte("services: {}\n"), 0o644))

	require.NoError(t, svc.CleanupLeakedScratchDirsOnStartup(ctx))

	for _, p := range scratch {
		_, err := os.Stat(p)
		require.ErrorIs(t, err, os.ErrNotExist, "scratch dir should be removed: %s", p)
	}
	_, err := os.Stat(realProject)
	assert.NoError(t, err, "real project dir must be kept")
}

func TestGitOpsSyncService_CleanupLeakedCloneDirsOnStartup_RemovesAll(t *testing.T) {
	ctx := t.Context()
	svc, _, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)

	workDir := t.TempDir()
	svc.repoService = &gitrepo.GitRepositoryService{Client: git.NewClient(workDir)}

	cloneDirs := []string{
		filepath.Join(workDir, "gitops-stale"),
		filepath.Join(workDir, "gitops-fresh"),
	}
	for _, p := range cloneDirs {
		require.NoError(t, os.MkdirAll(p, 0o755))
	}
	unrelated := filepath.Join(workDir, "keep-me")
	require.NoError(t, os.MkdirAll(unrelated, 0o755))

	require.NoError(t, svc.CleanupLeakedCloneDirsOnStartup(ctx))

	for _, p := range cloneDirs {
		_, err := os.Stat(p)
		require.ErrorIs(t, err, os.ErrNotExist, "clone scratch dir should be removed: %s", p)
	}
	_, err := os.Stat(unrelated)
	assert.NoError(t, err, "unrelated dir must be kept")
}

func TestProjectsRemoveStaleComposeFiles_RemovesStaleCustomComposeFiles(t *testing.T) {
	t.Parallel()

	projectPath := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(projectPath, "radarr.yaml"), []byte("services:\n  app:\n    image: nginx:alpine\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(projectPath, "sonarr.yaml"), []byte("services:\n  app:\n    image: nginx:alpine\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(projectPath, "values.yaml"), []byte("replicaCount: 2\nimage:\n  tag: latest\n"), 0o644))

	err := projects.RemoveStaleComposeFiles(t.Context(), projectPath, "sonarr.yaml", []string{"sonarr.yaml"})
	require.NoError(t, err)

	_, statErr := os.Stat(filepath.Join(projectPath, "radarr.yaml"))
	require.ErrorIs(t, statErr, os.ErrNotExist)

	_, statErr = os.Stat(filepath.Join(projectPath, "sonarr.yaml"))
	require.NoError(t, statErr)

	_, statErr = os.Stat(filepath.Join(projectPath, "values.yaml"))
	require.NoError(t, statErr)
}

func TestGitOpsSyncService_GetEnvironmentSyncLimits(t *testing.T) {
	ctx := t.Context()
	db := setupGitOpsProjectTestDB(t)
	settingsSvc, err := newGitOpsSettingsServiceForTest(t, ctx, db)
	require.NoError(t, err)

	require.NoError(t, settingsSvc.SetIntSetting(ctx, "gitSyncMaxFiles", 123))
	require.NoError(t, settingsSvc.SetIntSetting(ctx, "gitSyncMaxTotalSizeMb", 64))
	require.NoError(t, settingsSvc.SetIntSetting(ctx, "gitSyncMaxBinarySizeMb", 12))

	svc := &GitOpsSyncService{settingsService: settingsSvc}

	maxFiles, maxTotalSize, maxBinarySize := svc.getEnvironmentSyncLimits(ctx)

	require.Equal(t, 123, maxFiles)
	require.Equal(t, int64(64*1024*1024), maxTotalSize)
	require.Equal(t, int64(12*1024*1024), maxBinarySize)
}

func TestGitOpsSyncService_GetEffectiveSyncLimits(t *testing.T) {
	ctx := t.Context()
	t.Setenv("ARCANE_GIT_SYNC_MAX_FILES", "")
	t.Setenv("ARCANE_GIT_SYNC_MAX_TOTAL_SIZE_MB", "")
	t.Setenv("ARCANE_GIT_SYNC_MAX_BINARY_SIZE_MB", "")

	db := setupGitOpsProjectTestDB(t)
	settingsSvc, err := newGitOpsSettingsServiceForTest(t, ctx, db)
	require.NoError(t, err)

	require.NoError(t, settingsSvc.SetIntSetting(ctx, "gitSyncMaxFiles", 200))
	require.NoError(t, settingsSvc.SetIntSetting(ctx, "gitSyncMaxTotalSizeMb", 30))
	require.NoError(t, settingsSvc.SetIntSetting(ctx, "gitSyncMaxBinarySizeMb", 5))

	svc := &GitOpsSyncService{settingsService: settingsSvc}

	t.Run("preserves sync-specific limits when they exceed settings", func(t *testing.T) {
		syncRecord := &projectpkg.GitOpsSync{
			MaxSyncFiles:      500,
			MaxSyncTotalSize:  50 * 1024 * 1024,
			MaxSyncBinarySize: 10 * 1024 * 1024,
		}

		maxFiles, maxTotalSize, maxBinarySize := svc.getEffectiveSyncLimits(ctx, syncRecord)

		require.Equal(t, 500, maxFiles)
		require.Equal(t, int64(50*1024*1024), maxTotalSize)
		require.Equal(t, int64(10*1024*1024), maxBinarySize)
	})

	t.Run("preserves sync-specific limits when they are below settings", func(t *testing.T) {
		syncRecord := &projectpkg.GitOpsSync{
			MaxSyncFiles:      75,
			MaxSyncTotalSize:  8 * 1024 * 1024,
			MaxSyncBinarySize: 2 * 1024 * 1024,
		}

		maxFiles, maxTotalSize, maxBinarySize := svc.getEffectiveSyncLimits(ctx, syncRecord)

		require.Equal(t, 75, maxFiles)
		require.Equal(t, int64(8*1024*1024), maxTotalSize)
		require.Equal(t, int64(2*1024*1024), maxBinarySize)
	})

	t.Run("zero disables sync limits", func(t *testing.T) {
		syncRecord := &projectpkg.GitOpsSync{
			MaxSyncFiles:      0,
			MaxSyncTotalSize:  0,
			MaxSyncBinarySize: 0,
		}

		maxFiles, maxTotalSize, maxBinarySize := svc.getEffectiveSyncLimits(ctx, syncRecord)

		require.Equal(t, 0, maxFiles)
		require.Equal(t, int64(0), maxTotalSize)
		require.Equal(t, int64(0), maxBinarySize)
	})

	t.Run("environment variables override stored sync limits", func(t *testing.T) {
		t.Setenv("ARCANE_GIT_SYNC_MAX_FILES", "10000")
		t.Setenv("ARCANE_GIT_SYNC_MAX_TOTAL_SIZE_MB", "1024")
		t.Setenv("ARCANE_GIT_SYNC_MAX_BINARY_SIZE_MB", "12")
		settingsSvcEnv, svcErr := newGitOpsSettingsServiceForTest(t, ctx, db)
		require.NoError(t, svcErr)
		svcEnv := &GitOpsSyncService{settingsService: settingsSvcEnv}

		syncRecord := &projectpkg.GitOpsSync{
			MaxSyncFiles:      500,
			MaxSyncTotalSize:  50 * 1024 * 1024,
			MaxSyncBinarySize: 10 * 1024 * 1024,
		}

		maxFiles, maxTotalSize, maxBinarySize := svcEnv.getEffectiveSyncLimits(ctx, syncRecord)

		require.Equal(t, 10000, maxFiles)
		require.Equal(t, int64(1024*1024*1024), maxTotalSize)
		require.Equal(t, int64(12*1024*1024), maxBinarySize)
	})

	t.Run("environment variable zero disables runtime caps", func(t *testing.T) {
		t.Setenv("ARCANE_GIT_SYNC_MAX_FILES", "0")
		t.Setenv("ARCANE_GIT_SYNC_MAX_TOTAL_SIZE_MB", "0")
		t.Setenv("ARCANE_GIT_SYNC_MAX_BINARY_SIZE_MB", "0")
		settingsSvcEnv, svcErr := newGitOpsSettingsServiceForTest(t, ctx, db)
		require.NoError(t, svcErr)
		svcEnv := &GitOpsSyncService{settingsService: settingsSvcEnv}

		syncRecord := &projectpkg.GitOpsSync{
			MaxSyncFiles:      75,
			MaxSyncTotalSize:  8 * 1024 * 1024,
			MaxSyncBinarySize: 2 * 1024 * 1024,
		}

		maxFiles, maxTotalSize, maxBinarySize := svcEnv.getEffectiveSyncLimits(ctx, syncRecord)

		require.Equal(t, 0, maxFiles)
		require.Equal(t, int64(0), maxTotalSize)
		require.Equal(t, int64(0), maxBinarySize)
	})
}

func setupLifecycleValidationService(t *testing.T) (*GitOpsSyncService, context.Context) {
	t.Helper()
	ctx := t.Context()
	svc, _, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)
	require.NoError(t, svc.settingsService.UpdateSetting(ctx, "lifecycleEnabled", "true"))
	return svc, ctx
}

func TestValidateLifecycleConfig_AllNilNoError(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	require.NoError(t, svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{}))
}

func TestValidateLifecycleConfig_RejectsWhenGloballyDisabled(t *testing.T) {
	svc, _, _ := setupGitOpsSyncDirectoryTestService(t, &gitOpsSyncTestScheduler{}, nil)
	ctx := t.Context()
	// lifecycleEnabled defaults to false; do not enable.
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		scriptPath:  new("scripts/deploy.sh"),
		runnerImage: new("alpine:latest"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "disabled")
}

func TestValidateLifecycleConfig_RejectsAbsoluteScriptPath(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		scriptPath:  new("/etc/passwd"),
		runnerImage: new("alpine:latest"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "relative")
}

func TestValidateLifecycleConfig_RejectsTraversalScriptPath(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		scriptPath:  new("../outside.sh"),
		runnerImage: new("alpine:latest"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "escape")
}

func TestValidateLifecycleConfig_RejectsOverlongScriptPath(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	long := make([]byte, 257)
	for i := range long {
		long[i] = 'a'
	}
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		scriptPath:  new(string(long)),
		runnerImage: new("alpine:latest"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "256")
}

func TestValidateLifecycleConfig_RejectsScriptWithoutRunnerImageOnCreate(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	require.NoError(t, svc.settingsService.UpdateSetting(ctx, "lifecycleDefaultRunnerImage", " "))
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		scriptPath: new("scripts/deploy.sh"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "Runner image is required")
}

func TestValidateLifecycleConfig_AcceptsScriptWithDefaultRunnerImageOnCreate(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	require.NoError(t, svc.settingsService.UpdateSetting(ctx, "lifecycleDefaultRunnerImage", "alpine:latest"))
	require.NoError(t, svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		targetType:    new("project"),
		scriptPath:    new("scripts/deploy.sh"),
		syncDirectory: new(true),
	}))
}

func TestValidateLifecycleConfig_AcceptsScriptWithExistingRunnerImageOnUpdate(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	existing := &projectpkg.GitOpsSync{SyncDirectory: true}
	existing.PreDeployRunnerImage = new("alpine:latest")
	require.NoError(t, svc.validateLifecycleConfig(ctx, existing, lifecycleConfigInput{
		scriptPath: new("scripts/deploy.sh"),
	}))
}

func TestValidateLifecycleConfig_RejectsTimeoutZeroOrNegative(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	for _, v := range []int{0, -1, -3600} {
		err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
			timeoutSec: new(v),
		})
		require.Errorf(t, err, "expected error for timeoutSec=%d", v)
		require.Contains(t, err.Error(), "at least 1")
	}
}

func TestValidateLifecycleConfig_RejectsTimeoutAboveSettingCap(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	require.NoError(t, svc.settingsService.UpdateSetting(ctx, "lifecycleMaxTimeoutSec", "120"))
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		timeoutSec: new(300),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds")
}

func TestValidateLifecycleConfig_RejectsInvalidEnvKey(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		env: new("FOO-BAR=baz"),
	})
	require.Error(t, err)
}

func TestValidateLifecycleConfig_AcceptsValidEnv(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	require.NoError(t, svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		env: new("FOO=bar\nBAZ_2=qux"),
	}))
}

func TestValidateLifecycleConfig_RejectsRelativeMountSource(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		extraMounts: new("relative/path:/in/container"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "absolute")
}

func TestValidateLifecycleConfig_RejectsRelativeMountTarget(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		extraMounts: new("/host/path:relative/target"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "absolute")
}

func TestValidateLifecycleConfig_AllowsClearingScriptWithoutImage(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	existing := &projectpkg.GitOpsSync{}
	existing.PreDeployScriptPath = new("scripts/old.sh")
	existing.PreDeployRunnerImage = new("alpine:latest")
	require.NoError(t, svc.validateLifecycleConfig(ctx, existing, lifecycleConfigInput{
		scriptPath: new(""),
	}))
}

func TestValidateLifecycleConfig_RejectsScriptWithoutSyncDirectoryOnCreate(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		scriptPath:    new("scripts/deploy.sh"),
		runnerImage:   new("alpine:latest"),
		syncDirectory: new(false),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, common.ErrValidation)
	fieldErr, ok := errors.AsType[*types.FieldError](err)
	require.True(t, ok)
	require.Equal(t, "preDeployScriptPath", fieldErr.Field)
}

func TestValidateLifecycleConfig_AcceptsScriptWithSyncDirectoryOnCreate(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	require.NoError(t, svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		targetType:    new("project"),
		scriptPath:    new("scripts/deploy.sh"),
		runnerImage:   new("alpine:latest"),
		syncDirectory: new(true),
	}))
}

func TestValidateLifecycleConfig_RejectsLifecycleHookForSwarmStack(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	err := svc.validateLifecycleConfig(ctx, nil, lifecycleConfigInput{
		targetType:    new("swarm_stack"),
		scriptPath:    new("scripts/deploy.sh"),
		runnerImage:   new("alpine:latest"),
		syncDirectory: new(true),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, common.ErrValidation)
	fieldErr, ok := errors.AsType[*types.FieldError](err)
	require.True(t, ok)
	require.Equal(t, "preDeployScriptPath", fieldErr.Field)
	require.Contains(t, err.Error(), "project syncs")
}

func TestValidateLifecycleConfig_RejectsSwarmTargetChangeWithExistingLifecycleHook(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	existing := &projectpkg.GitOpsSync{TargetType: "project", SyncDirectory: true}
	existing.PreDeployScriptPath = new("scripts/deploy.sh")
	existing.PreDeployRunnerImage = new("alpine:latest")
	err := svc.validateLifecycleConfig(ctx, existing, lifecycleConfigInput{
		targetType: new("swarm_stack"),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, common.ErrValidation)
	fieldErr, ok := errors.AsType[*types.FieldError](err)
	require.True(t, ok)
	require.Equal(t, "preDeployScriptPath", fieldErr.Field)
	require.Contains(t, err.Error(), "project syncs")
}

func TestValidateLifecycleConfig_AcceptsScriptWhenExistingSyncHasSyncDirectory(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	existing := &projectpkg.GitOpsSync{SyncDirectory: true}
	require.NoError(t, svc.validateLifecycleConfig(ctx, existing, lifecycleConfigInput{
		scriptPath:  new("scripts/deploy.sh"),
		runnerImage: new("alpine:latest"),
	}))
}

func TestValidateLifecycleConfig_RejectsSyncDirectoryToggleOffWhileScriptStillSet(t *testing.T) {
	svc, ctx := setupLifecycleValidationService(t)
	existing := &projectpkg.GitOpsSync{SyncDirectory: true}
	existing.PreDeployScriptPath = new("scripts/deploy.sh")
	existing.PreDeployRunnerImage = new("alpine:latest")
	err := svc.validateLifecycleConfig(ctx, existing, lifecycleConfigInput{
		syncDirectory: new(false),
	})
	require.Error(t, err)
	require.ErrorIs(t, err, common.ErrValidation)
	fieldErr, ok := errors.AsType[*types.FieldError](err)
	require.True(t, ok)
	require.Equal(t, "preDeployScriptPath", fieldErr.Field)
}

func TestRedeployAfterSyncFailedError_FormatAndUnwrap(t *testing.T) {
	cause := errors.New("pre-deploy hook bombed")
	err := common.Classify(common.ErrRedeployAfterSyncFailed, fmt.Errorf("redeploy failed: %w", cause))

	require.Equal(t, "redeploy failed: pre-deploy hook bombed", err.Error())
	require.ErrorIs(t, err, cause, "Unwrap should expose the cause for errors.Is")

	require.ErrorIs(t, err, common.ErrRedeployAfterSyncFailed)
}

func (s *gitOpsSyncTestScheduler) Submit(_ context.Context, request types.SchedulerRequest) (types.SchedulerRun, error) {
	s.submitted = append(s.submitted, request)
	return types.SchedulerRun{ID: request.RunID, JobID: request.JobID, EnvironmentID: request.EnvironmentID, Status: types.RunStatusQueued}, nil
}

func installBackupTestTransport() {
	installBackupTestTransportOnce.Do(func() {
		client.InstallProtocol("http", server.NewClient(server.NewFilesystemLoader(osfs.New("/"))))
	})
}

func (s *gitOpsBackupTestScheduler) AddJob(_ context.Context, job types.SchedulerJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs == nil {
		s.jobs = make(map[string]types.SchedulerJob)
	}
	s.jobs[job.Name()] = job
	return nil
}

func (s *gitOpsBackupTestScheduler) RemoveJob(_ context.Context, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, name)
}

func (s *gitOpsBackupTestScheduler) HasJob(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.jobs[name]
	return ok
}

func (s *gitOpsBackupTestScheduler) Submit(ctx context.Context, request types.SchedulerRequest) (types.SchedulerRun, error) {
	s.mu.Lock()
	s.submitted = append(s.submitted, request)
	job := s.jobs[request.JobID]
	s.mu.Unlock()
	if job != nil {
		_, _ = job.Run(ctx)
	}
	return types.SchedulerRun{ID: request.RunID, JobID: request.JobID, EnvironmentID: request.EnvironmentID, Status: types.RunStatusQueued}, nil
}

func (s *gitOpsBackupTestScheduler) submitCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.submitted)
}

func setupGitOpsBackupTestService(t *testing.T, dockerHandler ...http.HandlerFunc) *backupTestEnv {
	t.Helper()
	installBackupTestTransport()

	ctx := t.Context()
	db := setupGitOpsProjectTestDB(t)
	require.NoError(t, db.AutoMigrate(&projectpkg.GitOpsSync{}, &projectpkg.ProjectTag{}, &gitrepo.GitRepository{}, &environment.Environment{}, &activity.Activity{}, &activity.ActivityMessage{}))

	settingsService, err := newGitOpsSettingsServiceForTest(t, ctx, db)
	require.NoError(t, err)

	projectsDir := t.TempDir()
	require.NoError(t, settingsService.UpdateSetting(ctx, "projectsDirectory", projectsDir))

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	})
	if len(dockerHandler) > 0 {
		handler = dockerHandler[0]
	}
	engine := httptest.NewServer(handler)
	t.Cleanup(engine.Close)
	dockerClient, err := mobyclient.New(mobyclient.WithHost(engine.URL), mobyclient.WithAPIVersion("1.41"))
	require.NoError(t, err)
	eventService := event.NewEventService(db, loadTestConfig(t), nil)
	projectService := projectpkg.NewProjectService(projectpkg.ProjectServiceParams{
		DB:              db,
		SettingsService: settingsService,
		EventService:    eventService,
		DockerService:   newGitOpsTestDockerService(t, settingsService).WithClient(dockerClient),
		Config:          loadTestConfig(t),
	})
	repoService := gitrepo.NewGitRepositoryService(db, t.TempDir(), eventService, settingsService)

	scheduler := &gitOpsBackupTestScheduler{}
	service := NewGitOpsSyncService(GitOpsSyncServiceParams{
		DB:              db,
		RepoService:     repoService,
		ProjectService:  projectService,
		EventService:    eventService,
		SettingsService: settingsService,
		SwarmService: swarm.NewSwarmService(swarm.SwarmServiceParams{
			SettingsService: settingsService,
			RegistryService: &registry.ContainerRegistryService{},
		}),
		Ctx:       ctx,
		Scheduler: scheduler,
		Admission: newGitOpsAdmissionGateForTest(t),
	})
	// The test scheduler runs submitted jobs inline, which runs the sync workflow.
	harness := flowtest.New(t, activity.NewActivityService(db, nil))
	require.NoError(t, service.RegisterWorkflows(harness.Engine))
	harness.Start(t)

	bare := filepath.Join(t.TempDir(), "backups.git")
	_, err = gogit.PlainInit(bare, true)
	require.NoError(t, err)
	repoURL := "http://localhost" + bare

	require.NoError(t, db.Create(&gitrepo.GitRepository{
		ID:       "repo-backup",
		Name:     "backup-remote",
		URL:      repoURL,
		AuthType: "none",
		Enabled:  true,
	}).Error)

	projectPath := filepath.Join(projectsDir, "demo-project")
	require.NoError(t, os.MkdirAll(projectPath, 0o755))
	writeBackupProjectFile(t, projectPath, "compose.yaml", "services:\n  app:\n    image: nginx:1.27-alpine\n")

	project := &projectpkg.Project{
		ID:      "proj-backup",
		Name:    "demo-project",
		DirName: new("demo-project"),
		Path:    projectPath,
		Status:  projectpkg.ProjectStatusStopped,
	}
	require.NoError(t, db.Create(project).Error)

	return &backupTestEnv{
		service:     service,
		db:          db,
		scheduler:   scheduler,
		projectsDir: projectsDir,
		projectPath: projectPath,
		project:     project,
		repoURL:     repoURL,
		remote:      git.NewClient(t.TempDir()),
	}
}

func writeBackupProjectFile(t *testing.T, root, relative, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(relative))
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(content), 0o644))
}

func (e *backupTestEnv) createBackup(t *testing.T, req types.GitOpsSync) *projectpkg.GitOpsSync {
	t.Helper()
	req.Name = cmp.Or(req.Name, "demo-backup")
	req.RepositoryID = cmp.Or(req.RepositoryID, "repo-backup")
	req.Branch = cmp.Or(req.Branch, "main")
	req.Mode = cmp.Or(req.Mode, types.GitOpsSyncModeBackup)
	req.ProjectID = cmp.Or(req.ProjectID, &e.project.ID)
	req.BackupDirectory = cmp.Or(req.BackupDirectory, "backups/demo")
	syncRecord, err := e.service.CreateSync(t.Context(), "0", SyncUpdate{
		Request: req,
		Actor:   types.SystemUser,
	})
	require.NoError(t, err)
	return syncRecord
}

func (e *backupTestEnv) reload(t *testing.T, id string) *projectpkg.GitOpsSync {
	t.Helper()
	var syncRecord projectpkg.GitOpsSync
	require.NoError(t, e.db.Where("id = ?", id).First(&syncRecord).Error)
	return &syncRecord
}

func (e *backupTestEnv) checkoutRemote(t *testing.T) string {
	t.Helper()
	repoPath, err := e.remote.Clone(t.Context(), e.repoURL, "main", git.AuthConfig{AuthType: "none"}, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(repoPath) })
	return repoPath
}

func (e *backupTestEnv) remoteHead(t *testing.T) string {
	t.Helper()
	head, exists, err := e.remote.RemoteBranchHead(t.Context(), e.repoURL, "main", git.AuthConfig{AuthType: "none"})
	require.NoError(t, err)
	require.True(t, exists)
	return head
}

func pushRemoteCommit(t *testing.T, remote *git.Client, repoURL, message string, files map[string]string) {
	t.Helper()
	auth := git.AuthConfig{AuthType: "none"}
	checkout, err := remote.CheckoutForWrite(t.Context(), repoURL, "main", auth)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(checkout.RepoPath) }()

	request := git.CommitRequest{Message: message, AuthorName: "Other", AuthorEmail: "other@localhost"}
	for path, content := range files {
		if content == "" {
			request.Remove = append(request.Remove, path)
			continue
		}
		request.Files = append(request.Files, git.CommitFile{Path: path, Content: []byte(content)})
	}
	_, _, err = remote.CommitAndPush(t.Context(), checkout, request, auth)
	require.NoError(t, err)
}

func TestGitOpsBackup_FirstRunPushesSelectedFiles(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	writeBackupProjectFile(t, env.projectPath, "config/app.conf", "key = value\n")

	syncRecord := env.createBackup(t, types.GitOpsSync{BackupPaths: []string{"compose.yaml", "config"}})

	require.Equal(t, types.GitOpsSyncModeBackup, syncRecord.Mode)
	require.Equal(t, "backups/demo", syncRecord.BackupDirectory)
	require.Equal(t, "backups/demo/compose.yaml", syncRecord.ComposePath)

	stored := env.reload(t, syncRecord.ID)
	require.NotNil(t, stored.LastSyncStatus)
	assert.Equal(t, "success", *stored.LastSyncStatus)
	assert.NotNil(t, stored.LastBackupAt)
	assert.Equal(t, types.GitOpsBackupStateBackedUp, stored.BackupState())
	assert.False(t, stored.BackupConflict)
	assert.Nil(t, stored.BackupFailureReason)
	require.NotNil(t, stored.LastSyncCommit)
	assert.Equal(t, env.remoteHead(t), *stored.LastSyncCommit)
	require.NotNil(t, stored.LastBackupSnapshot)

	repoPath := env.checkoutRemote(t)
	composeBytes, err := os.ReadFile(filepath.Join(repoPath, "backups", "demo", "compose.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(composeBytes), "nginx:1.27-alpine")
	assert.FileExists(t, filepath.Join(repoPath, "backups", "demo", "config", "app.conf"))

	assert.NoFileExists(t, filepath.Join(repoPath, "backups", "demo", backup.LegacyBackupManifestFileName))

	snapshot := stored.BackupSnapshot()
	assert.Len(t, snapshot, 2)
	assert.Equal(t, kit.SHA256Hex(composeBytes)+backup.BackupModeRegular, snapshot["compose.yaml"])
}

func TestGitOpsBackup_UnchangedContentMakesNoNewCommit(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})
	firstHead := env.remoteHead(t)

	result, err := env.service.PerformSync(t.Context(), SyncRequest{
		EnvironmentID: "0",
		SyncID:        syncRecord.ID,
		Actor:         types.SystemUser,
	})
	require.NoError(t, err)
	assert.True(t, result.Success)
	assert.Contains(t, result.Message, "already contains")
	assert.Equal(t, firstHead, env.remoteHead(t))

	stored := env.reload(t, syncRecord.ID)
	require.NotNil(t, stored.LastSyncStatus)
	assert.Equal(t, "success", *stored.LastSyncStatus)
	assert.Equal(t, types.GitOpsBackupStateBackedUp, stored.BackupState())
}

func TestGitOpsBackup_AddsAndRemovesFilesAndKeepsUnrelatedRemoteFiles(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	writeBackupProjectFile(t, env.projectPath, "config/app.conf", "key = value\n")
	writeBackupProjectFile(t, env.projectPath, "config/extra.conf", "extra = 1\n")
	syncRecord := env.createBackup(t, types.GitOpsSync{BackupPaths: []string{"compose.yaml", "config"}})

	pushRemoteCommit(t, env.remote, env.repoURL, "unrelated docs", map[string]string{"docs/readme.md": "docs\n"})

	require.NoError(t, os.Remove(filepath.Join(env.projectPath, "config", "extra.conf")))
	writeBackupProjectFile(t, env.projectPath, "scripts/run.sh", "#!/bin/sh\necho hi\n")

	_, err := env.service.UpdateSync(t.Context(), "0", syncRecord.ID, SyncUpdate{
		Request: types.GitOpsSync{
			BackupPaths: []string{"compose.yaml", "config", "scripts"},
		},
		Submitted: map[string]bool{"backupPaths": true},
		Actor:     types.SystemUser,
	})
	require.NoError(t, err)

	result, err := env.service.PerformSync(t.Context(), SyncRequest{
		EnvironmentID: "0",
		SyncID:        syncRecord.ID,
		Actor:         types.SystemUser,
	})
	require.NoError(t, err)
	require.True(t, result.Success)

	repoPath := env.checkoutRemote(t)
	assert.FileExists(t, filepath.Join(repoPath, "backups", "demo", "scripts", "run.sh"))
	assert.FileExists(t, filepath.Join(repoPath, "backups", "demo", "config", "app.conf"))
	assert.FileExists(t, filepath.Join(repoPath, "docs", "readme.md"))
	assert.NoFileExists(t, filepath.Join(repoPath, "backups", "demo", "config", "extra.conf"))
}

func TestGitOpsBackup_EnvFilesOnlyIncludedWhenListedExplicitly(t *testing.T) {
	tests := []struct {
		name        string
		paths       []string
		wantEnvFile bool
	}{
		{name: "directory selection skips env files", paths: []string{"config"}, wantEnvFile: false},
		{name: "explicit env file is included", paths: []string{"config", ".env"}, wantEnvFile: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := setupGitOpsBackupTestService(t)
			writeBackupProjectFile(t, env.projectPath, ".env", "TOKEN=secret\n")
			writeBackupProjectFile(t, env.projectPath, "config/app.conf", "key = value\n")
			writeBackupProjectFile(t, env.projectPath, "config/.env", "TOKEN=nested\n")
			writeBackupProjectFile(t, env.projectPath, "config/staging.env", "TOKEN=staging\n")

			env.createBackup(t, types.GitOpsSync{BackupPaths: test.paths})

			repoPath := env.checkoutRemote(t)
			assert.FileExists(t, filepath.Join(repoPath, "backups", "demo", "compose.yaml"))
			assert.FileExists(t, filepath.Join(repoPath, "backups", "demo", "config", "app.conf"))
			assert.NoFileExists(t, filepath.Join(repoPath, "backups", "demo", "config", ".env"))
			assert.NoFileExists(t, filepath.Join(repoPath, "backups", "demo", "config", "staging.env"))
			if test.wantEnvFile {
				assert.FileExists(t, filepath.Join(repoPath, "backups", "demo", ".env"))
			} else {
				assert.NoFileExists(t, filepath.Join(repoPath, "backups", "demo", ".env"))
			}
		})
	}
}

func TestGitOpsBackup_RemoteEditConflictsThenResolvesWithArcane(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})

	pushRemoteCommit(t, env.remote, env.repoURL, "edited backup outside arcane", map[string]string{
		"backups/demo/compose.yaml": "services:\n  app:\n    image: tampered\n",
	})
	writeBackupProjectFile(t, env.projectPath, "compose.yaml", "services:\n  app:\n    image: nginx:1.28-alpine\n")

	_, err := env.service.PerformSync(t.Context(), SyncRequest{
		EnvironmentID: "0",
		SyncID:        syncRecord.ID,
		Actor:         types.SystemUser,
	})
	require.Error(t, err)
	require.ErrorIs(t, err, common.ErrConflict)

	stored := env.reload(t, syncRecord.ID)
	assert.True(t, stored.BackupConflict)
	assert.Equal(t, types.GitOpsBackupStateNeedsAttention, stored.BackupState())
	require.NotNil(t, stored.BackupFailureReason)
	assert.Equal(t, types.GitOpsBackupFailureConflict, *stored.BackupFailureReason)

	preview, err := env.service.PreviewBackup(t.Context(), "0", syncRecord.ID)
	require.NoError(t, err)
	assert.Equal(t, backup.BackupPreviewConflict, preview.State)
	assert.NotEmpty(t, preview.Conflicts)

	_, err = env.service.ResolveBackupConflict(t.Context(), "0", syncRecord.ID, types.GitOpsResolveBackupConflictRequest{
		Strategy: types.GitOpsBackupConflictUseRepository,
	}, types.SystemUser)
	require.ErrorIs(t, err, common.ErrValidation)

	result, err := env.service.ResolveBackupConflict(t.Context(), "0", syncRecord.ID, types.GitOpsResolveBackupConflictRequest{
		Strategy: types.GitOpsBackupConflictUseArcane,
	}, types.SystemUser)
	require.NoError(t, err)
	require.True(t, result.Success)

	resolved := env.reload(t, syncRecord.ID)
	assert.False(t, resolved.BackupConflict)
	assert.Nil(t, resolved.BackupFailureReason)
	assert.Equal(t, types.GitOpsBackupStateBackedUp, resolved.BackupState())

	repoPath := env.checkoutRemote(t)
	composeBytes, err := os.ReadFile(filepath.Join(repoPath, "backups", "demo", "compose.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(composeBytes), "nginx:1.28-alpine")
}

func TestGitOpsBackup_OccupiedDestinationNeedsAttention(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	pushRemoteCommit(t, env.remote, env.repoURL, "pre-existing files", map[string]string{
		"backups/demo/unrelated.txt": "not an arcane backup\n",
	})

	syncRecord := env.createBackup(t, types.GitOpsSync{})

	stored := env.reload(t, syncRecord.ID)
	assert.True(t, stored.BackupConflict)
	assert.Equal(t, types.GitOpsBackupStateNeedsAttention, stored.BackupState())
	require.NotNil(t, stored.BackupFailureReason)
	assert.Equal(t, types.GitOpsBackupFailureDestinationOccupied, *stored.BackupFailureReason)
	assert.Nil(t, stored.LastBackupAt)
}

func TestGitOpsBackup_AdoptsMatchingRemoteWithoutSnapshot(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})
	head := env.remoteHead(t)

	require.NoError(t, env.db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", syncRecord.ID).
		Update("last_backup_snapshot", nil).Error)

	result, err := env.service.PerformSync(t.Context(), SyncRequest{
		EnvironmentID: "0",
		SyncID:        syncRecord.ID,
		Actor:         types.SystemUser,
	})
	require.NoError(t, err)
	assert.True(t, result.Success)
	assert.Equal(t, head, env.remoteHead(t))

	stored := env.reload(t, syncRecord.ID)
	assert.False(t, stored.BackupConflict)
	assert.Equal(t, types.GitOpsBackupStateBackedUp, stored.BackupState())
}

func TestGitOpsBackup_SucceedsOnTopOfAnotherWritersCommit(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})

	pushRemoteCommit(t, env.remote, env.repoURL, "other writer", map[string]string{"other/notes.txt": "notes\n"})
	writeBackupProjectFile(t, env.projectPath, "compose.yaml", "services:\n  app:\n    image: nginx:1.29-alpine\n")

	result, err := env.service.PerformSync(t.Context(), SyncRequest{
		EnvironmentID: "0",
		SyncID:        syncRecord.ID,
		Actor:         types.SystemUser,
	})
	require.NoError(t, err)
	require.True(t, result.Success)

	repoPath := env.checkoutRemote(t)
	assert.FileExists(t, filepath.Join(repoPath, "other", "notes.txt"))
	composeBytes, err := os.ReadFile(filepath.Join(repoPath, "backups", "demo", "compose.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(composeBytes), "nginx:1.29-alpine")
}

func TestGitOpsBackup_CreateValidation(t *testing.T) {
	syncDirectory := true
	scriptPath := "deploy.sh"

	tests := []struct {
		wantErr   error
		mutate    func(t *testing.T, env *backupTestEnv)
		submitted map[string]bool
		name      string
		request   types.GitOpsSync
	}{
		{
			name: "project deployed from git",
			mutate: func(t *testing.T, env *backupTestEnv) {
				t.Helper()
				require.NoError(t, env.db.Model(&projectpkg.Project{}).Where("id = ?", env.project.ID).
					Update("gitops_managed_by", "sync-deploy").Error)
			},
			wantErr: common.ErrConflict,
		},
		{
			name: "second backup for the same project",
			mutate: func(t *testing.T, env *backupTestEnv) {
				t.Helper()
				env.createBackup(t, types.GitOpsSync{})
			},
			request: types.GitOpsSync{Name: "second", BackupDirectory: "backups/other"},
			wantErr: common.ErrConflict,
		},
		{
			name: "overlapping destination on the same branch",
			mutate: func(t *testing.T, env *backupTestEnv) {
				t.Helper()
				other := &projectpkg.Project{
					ID:      "proj-other",
					Name:    "other-project",
					DirName: new("other-project"),
					Path:    filepath.Join(env.projectsDir, "other-project"),
					Status:  projectpkg.ProjectStatusStopped,
				}
				writeBackupProjectFile(t, other.Path, "compose.yaml", "services: {}\n")
				require.NoError(t, env.db.Create(other).Error)
				env.createBackup(t, types.GitOpsSync{})
				env.project = other
			},
			request: types.GitOpsSync{Name: "nested", BackupDirectory: "backups/demo/nested"},
			wantErr: common.ErrConflict,
		},
		{
			name:    "deployment-only directory sync",
			request: types.GitOpsSync{SyncDirectory: syncDirectory},
			wantErr: common.ErrValidation,
		},
		{
			name:      "deployment-only pre-deploy script",
			request:   types.GitOpsSync{PreDeployScriptPath: &scriptPath},
			submitted: map[string]bool{"preDeployScriptPath": true},
			wantErr:   common.ErrValidation,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := setupGitOpsBackupTestService(t)
			writeBackupProjectFile(t, env.projectPath, "config/app.conf", "key = value\n")
			writeBackupProjectFile(t, env.projectPath, ".env", "TOKEN=secret\n")
			if test.mutate != nil {
				test.mutate(t, env)
			}
			request := test.request
			request.Mode = cmp.Or(request.Mode, types.GitOpsSyncModeBackup)
			request.Name = cmp.Or(request.Name, "demo-backup")
			request.RepositoryID = "repo-backup"
			request.Branch = "main"
			request.ProjectID = &env.project.ID
			request.BackupDirectory = cmp.Or(request.BackupDirectory, "backups/demo")

			_, err := env.service.CreateSync(t.Context(), "0", SyncUpdate{
				Request:   request,
				Submitted: test.submitted,
				Actor:     types.SystemUser,
			})
			require.Error(t, err)
			assert.ErrorIs(t, err, test.wantErr)
		})
	}
}

func TestGitOpsBackup_CreateWithoutProjectIsRejected(t *testing.T) {
	env := setupGitOpsBackupTestService(t)

	_, err := env.service.CreateSync(t.Context(), "0", SyncUpdate{
		Request: types.GitOpsSync{
			Name:            "demo-backup",
			RepositoryID:    "repo-backup",
			Branch:          "main",
			Mode:            types.GitOpsSyncModeBackup,
			BackupDirectory: "backups/demo",
		},
		Actor: types.SystemUser,
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, common.ErrValidation)
}

func TestGitOpsBackup_SaveSignalMarksPendingAndRunsAfterDebounce(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})
	firstHead := env.remoteHead(t)

	env.service.backups.debounce = 50 * time.Millisecond
	env.service.SubscribeProjectFileChanges()

	writeBackupProjectFile(t, env.projectPath, "compose.yaml", "services:\n  app:\n    image: nginx:1.29-alpine\n")
	env.service.projectService.FilesChanged.Publish(env.project.ID)

	require.Eventually(t, func() bool {
		head, exists, err := env.remote.RemoteBranchHead(t.Context(), env.repoURL, "main", git.AuthConfig{AuthType: "none"})
		return err == nil && exists && head != firstHead
	}, 5*time.Second, 25*time.Millisecond)
	require.Positive(t, env.scheduler.submitCount())
	require.NotEqual(t, firstHead, env.remoteHead(t))

	require.Eventually(t, func() bool {
		stored := env.reload(t, syncRecord.ID)
		return stored.LastSyncStatus != nil && *stored.LastSyncStatus == "success" && !stored.BackupPending
	}, 5*time.Second, 25*time.Millisecond)

	stored := env.reload(t, syncRecord.ID)
	require.NotNil(t, stored.LastBackupAt)
	assert.False(t, stored.BackupPending)
	assert.Equal(t, types.GitOpsBackupStateBackedUp, stored.BackupState())
}

func TestGitOpsBackup_SaveSignalOnlyMarksPendingWhenBothTriggersAreOff(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})
	head := env.remoteHead(t)

	_, err := env.service.UpdateSync(t.Context(), "0", syncRecord.ID, SyncUpdate{
		Request:   types.GitOpsSync{AutoSync: false, BackupOnSave: false},
		Submitted: map[string]bool{"autoSync": true, "backupOnSave": true},
		Actor:     types.SystemUser,
	})
	require.NoError(t, err)

	env.service.backups.debounce = 50 * time.Millisecond
	env.service.SubscribeProjectFileChanges()

	writeBackupProjectFile(t, env.projectPath, "compose.yaml", "services:\n  app:\n    image: nginx:1.29-alpine\n")
	env.service.projectService.FilesChanged.Publish(env.project.ID)

	require.Eventually(t, func() bool {
		return env.reload(t, syncRecord.ID).BackupPending
	}, 5*time.Second, 25*time.Millisecond)

	time.Sleep(300 * time.Millisecond)
	assert.Equal(t, head, env.remoteHead(t))

	stored := env.reload(t, syncRecord.ID)
	assert.True(t, stored.BackupPending)
	assert.Equal(t, types.GitOpsBackupStatePaused, stored.BackupState())
}

func TestGitOpsBackup_ReconcileInterruptedBackupsOnStartup(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})

	require.NoError(t, env.db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", syncRecord.ID).
		Update("last_sync_status", backup.BackupStatusRunning).Error)

	require.NoError(t, env.service.ReconcileInterruptedBackupsOnStartup(t.Context()))

	stored := env.reload(t, syncRecord.ID)
	require.NotNil(t, stored.LastSyncStatus)
	assert.Equal(t, "failed", *stored.LastSyncStatus)
	assert.True(t, stored.BackupPending)
	assert.NotNil(t, stored.BackupPendingSince)
	assert.Equal(t, types.GitOpsBackupStateFailed, stored.BackupState())
}

func TestGitOpsBackup_DeletingProjectRemovesBackupSync(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	syncRecord := env.createBackup(t, types.GitOpsSync{})
	require.NoError(t, os.Remove(filepath.Join(env.projectPath, "compose.yaml")))

	require.NoError(t, env.service.projectService.DestroyProject(t.Context(), env.project.ID, projectpkg.DestroyOptions{
		RemoveFiles: true,
	}, types.SystemUser))

	var remaining int64
	require.NoError(t, env.db.Model(&projectpkg.GitOpsSync{}).Where("id = ?", syncRecord.ID).Count(&remaining).Error)
	assert.Zero(t, remaining)
}

func gitopsScopeContext(t *testing.T, target string, bodies map[string]any) context.Context {
	t.Helper()
	return httpx.WithEnvironmentScope(t.Context(), &httpx.EnvironmentScope{
		IDs:     []string{"a", "b", "c"},
		Request: httptest.NewRequest(http.MethodGet, target, http.NoBody),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, ok := bodies[strings.Split(strings.TrimPrefix(r.URL.Path, "/api/agents/"), "/")[0]]
			if !ok {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"detail":"environment offline"}`))
				return
			}
			_ = json.MarshalWrite(w, body)
		}),
		Resolve: func(_ context.Context, id string) (types.EnvironmentRef, error) {
			return types.EnvironmentRef{ID: id, Name: "Env " + id}, nil
		},
	})
}

func TestAggregateSyncsSumsCounts(t *testing.T) {
	ctx := gitopsScopeContext(t, "/api/agents/a,b,c/gitops/syncs", map[string]any{
		"a": types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]{
			Success: true,
			Data:    []types.GitOpsSync{{ID: "s1", Name: "web"}},
			Counts: types.GitOpsSyncCounts{
				TotalSyncs:  1,
				ActiveSyncs: 1,
				DeploySyncs: 1,
			},
		},
		"b": types.PaginatedWithCounts[types.GitOpsSync, types.GitOpsSyncCounts]{
			Success: true,
			Data:    []types.GitOpsSync{{ID: "s2", Name: "api"}},
			Counts: types.GitOpsSyncCounts{
				TotalSyncs:         3,
				SuccessfulSyncs:    1,
				BackupSyncs:        1,
				BidirectionalSyncs: 2,
			},
		},
	})

	body, err := (&GitOpsSyncService{}).AggregateSyncs(ctx, pagination.QueryParams{
		SortParams: pagination.SortParams{Sort: "name", Order: pagination.SortAsc},
		Params:     pagination.Params{Limit: 20},
	})
	require.NoError(t, err)

	require.Equal(t, types.GitOpsSyncCounts{
		TotalSyncs:         4,
		ActiveSyncs:        1,
		SuccessfulSyncs:    1,
		DeploySyncs:        1,
		BackupSyncs:        1,
		BidirectionalSyncs: 2,
	}, body.Counts)
	require.Len(t, body.Data, 2)
	require.Equal(t, "api", body.Data[0].Name)
	require.Equal(t, types.EnvironmentRef{ID: "b", Name: "Env b"}, body.Data[0].Environment())
	require.Len(t, body.FailedEnvironments, 1)
}

func TestValidateSwarmStackName(t *testing.T) {
	require.NoError(t, validateSwarmStackName("swarm_stack", "my-app"))
	require.NoError(t, validateSwarmStackName("swarm_stack", " my-app "))
	require.NoError(t, validateSwarmStackName("project", "My App"))
	require.NoError(t, validateSwarmStackName("", "My App"))

	err := validateSwarmStackName("swarm_stack", "My App")
	require.ErrorIs(t, err, common.ErrValidation)
	var fieldErr *types.FieldError
	require.ErrorAs(t, err, &fieldErr)
	require.Equal(t, "name", fieldErr.Field)
}

func TestRetiredBidirectionalSyncCannotBeCreatedOrRun(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	ctx := t.Context()
	_, err := env.service.CreateSync(ctx, "0", SyncUpdate{
		Request: types.GitOpsSync{Mode: types.GitOpsSyncModeBidirectional},
		Actor:   types.SystemUser,
	})
	require.ErrorIs(t, err, errBidirectionalRetired)

	record := env.createBackup(t, types.GitOpsSync{})
	require.NoError(t, env.service.db.WithContext(ctx).Model(record).Update("mode", types.GitOpsSyncModeBidirectional).Error)
	_, err = env.service.PerformSync(ctx, SyncRequest{EnvironmentID: "0", SyncID: record.ID, Actor: types.SystemUser})
	require.ErrorIs(t, err, errBidirectionalRetired)

	_, err = env.service.UpdateSync(ctx, "0", record.ID, SyncUpdate{Request: types.GitOpsSync{AutoSync: true}, Submitted: map[string]bool{"autoSync": true}})
	require.ErrorIs(t, err, errBidirectionalRetired)
	require.NoError(t, env.service.DeleteSync(ctx, "0", record.ID, SyncDelete{Actor: types.SystemUser}))
}

func TestRetiredDeploymentSyncCannotBeCreatedOrRun(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	ctx := t.Context()
	_, err := env.service.CreateSync(ctx, "0", SyncUpdate{
		Request: types.GitOpsSync{Mode: types.GitOpsSyncModeDeploy},
		Actor:   types.SystemUser,
	})
	require.ErrorIs(t, err, errDeploymentSyncRetired)

	record := env.createBackup(t, types.GitOpsSync{})
	require.NoError(t, env.service.db.WithContext(ctx).Model(record).Update("mode", types.GitOpsSyncModeDeploy).Error)
	_, err = env.service.PerformSync(ctx, SyncRequest{EnvironmentID: "0", SyncID: record.ID, Actor: types.SystemUser})
	require.ErrorIs(t, err, errDeploymentSyncRetired)
	_, err = env.service.UpdateSync(ctx, "0", record.ID, SyncUpdate{Request: types.GitOpsSync{AutoSync: true}, Submitted: map[string]bool{"autoSync": true}})
	require.ErrorIs(t, err, errDeploymentSyncRetired)
}

func (s *gitOpsSyncTestScheduler) AddJob(_ context.Context, job types.SchedulerJob) error {
	s.added = append(s.added, job.Name())
	return nil
}

func (s *gitOpsSyncTestScheduler) RemoveJob(_ context.Context, name string) {
	s.removed = append(s.removed, name)
}

func (s *gitOpsSyncTestScheduler) HasJob(_ string) bool {
	return false
}

func TestGitOpsBackup_CreatingScheduleDoesNotPublish(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	pushRemoteCommit(t, env.remote, env.repoURL, "Seed backup destination", map[string]string{"README": "Backups"})
	previous := env.remoteHead(t)
	schedule, err := env.service.CreateSync(t.Context(), "0", SyncUpdate{
		Request: types.GitOpsSync{
			Name:            "scheduled-backup",
			Mode:            types.GitOpsSyncModeBackup,
			ProjectID:       &env.project.ID,
			RepositoryID:    "repo-backup",
			Branch:          "main",
			BackupDirectory: "backups/demo",
			AutoSync:        true,
			SyncInterval:    60,
		},
		Submitted: map[string]bool{"autoSync": true, "syncInterval": true, "runOnCreate": true, "backupOnSave": true},
		Actor:     types.SystemUser,
	})
	require.NoError(t, err)
	assert.True(t, schedule.AutoSync)
	assert.False(t, schedule.BackupOnSave)
	assert.Nil(t, schedule.LastBackupAt)
	assert.Equal(t, previous, env.remoteHead(t))

	_, err = env.service.PerformSync(t.Context(), SyncRequest{SyncID: schedule.ID, EnvironmentID: "0", Actor: types.SystemUser})
	require.NoError(t, err)
	assert.NotEqual(t, previous, env.remoteHead(t))
}

func TestGitOpsBackup_PublishesManagedSwarmBundlesWithCiphertext(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ARCANE_SWARM_STACK_SOURCES_DIRECTORY", root)
	env := setupGitOpsBackupTestService(t)
	for _, backup := range []struct{ target, folder string }{
		{"swarm_stack", "stacks"},
		{"swarm_service", "services"},
	} {
		t.Run(backup.target, func(t *testing.T) {
			const name = "qa-example"
			bundle := filepath.Join(root, backup.folder, name)
			const compose = "services:\n  app:\n    image: busybox:1.37\n"
			writeBackupProjectFile(t, bundle, types.SwarmCDComposePath, compose)
			writeBackupProjectFile(t, bundle, "files/example.conf", "config")
			// An unreadable SOPS file can still be preserved byte for byte.
			identity, err := age.GenerateX25519Identity()
			require.NoError(t, err)
			ciphertext, err := libswarm.EncryptSourceSecret([]byte("token: fixture\n"), "secrets/token.yaml", identity.Recipient().String())
			require.NoError(t, err)
			writeBackupProjectFile(t, bundle, "secrets/token.yaml", string(ciphertext))

			destination := filepath.ToSlash(filepath.Join(backup.folder, name))
			schedule, err := env.service.CreateSync(t.Context(), "0", SyncUpdate{
				Request: types.GitOpsSync{
					Name:            backup.target,
					ProjectName:     name,
					Mode:            types.GitOpsSyncModeBackup,
					TargetType:      backup.target,
					RepositoryID:    "repo-backup",
					Branch:          "main",
					BackupDirectory: destination,
				},
				Submitted: map[string]bool{"autoSync": true, "backupOnSave": true},
				Actor:     types.SystemUser,
			})
			require.NoError(t, err)
			require.NotNil(t, schedule.LastBackupAt, "%v", kit.FromPtr(schedule.LastSyncError))
			checkout := env.checkoutRemote(t)
			for file, content := range map[string]string{
				types.SwarmCDComposePath: compose,
				"files/example.conf":     "config",
				"secrets/token.yaml":     string(ciphertext),
			} {
				got, readErr := os.ReadFile(filepath.Join(checkout, destination, file))
				require.NoError(t, readErr)
				assert.Equal(t, content, string(got))
			}
		})
	}
}

func TestGitOpsBackup_BrowsesFilesAtSelectedRevision(t *testing.T) {
	env := setupGitOpsBackupTestService(t)
	writeBackupProjectFile(t, env.projectPath, "config/original.txt", "first revision")
	syncRecord := env.createBackup(t, types.GitOpsSync{BackupPaths: []string{"config"}})
	revision := env.remoteHead(t)
	require.NoError(t, os.Remove(filepath.Join(env.projectPath, "config", "original.txt")))
	writeBackupProjectFile(t, env.projectPath, "config/replacement.txt", "second revision")

	_, err := env.service.PerformSync(t.Context(), SyncRequest{SyncID: syncRecord.ID, EnvironmentID: "0", Actor: types.SystemUser})
	require.NoError(t, err)

	oldFiles, err := env.service.BrowseFiles(t.Context(), "0", syncRecord.ID, "backups/demo/config", revision)
	require.NoError(t, err)
	require.Len(t, oldFiles.Files, 1)
	assert.Equal(t, "original.txt", oldFiles.Files[0].Name)

	newFiles, err := env.service.BrowseFiles(t.Context(), "0", syncRecord.ID, "backups/demo/config", "")
	require.NoError(t, err)
	require.Len(t, newFiles.Files, 1)
	assert.Equal(t, "replacement.txt", newFiles.Files[0].Name)

	oldContent, err := env.service.ReadBackupPreview(t.Context(), "0", syncRecord.ID, "config/original.txt", revision)
	require.NoError(t, err)
	assert.Equal(t, "first revision", oldContent)

	newContent, err := env.service.ReadBackupPreview(t.Context(), "0", syncRecord.ID, "config/replacement.txt", "")
	require.NoError(t, err)
	assert.Equal(t, "second revision", newContent)

	_, err = env.service.ReadBackupPreview(t.Context(), "0", syncRecord.ID, "../original.txt", revision)
	require.Error(t, err)
	_, err = env.service.ReadBackupPreview(t.Context(), "0", syncRecord.ID, "config/replacement.txt", revision)
	require.Error(t, err)

	_, err = env.service.BrowseFiles(t.Context(), "0", syncRecord.ID, "..", revision)
	require.ErrorContains(t, err, "within the backup directory")
}

func TestRepositoryImportRejectsStandaloneService(t *testing.T) {
	fixture := setupGitOpsBackupTestService(t)
	pushRemoteCommit(t, fixture.remote, fixture.repoURL, "Standalone service source", map[string]string{
		"services/demo/compose.yml": "services: {app: {image: busybox}}\n",
	})
	request := types.GitStackSourceImportRequest{
		RepositoryID: "repo-backup", Branch: "main", ComposePath: "services/demo/compose.yml",
		StackName: "demo", ServiceSource: true,
	}
	_, err := fixture.service.ReviewImportedStack(t.Context(), "0", request)
	require.ErrorIs(t, err, common.ErrBadRequest)
	require.ErrorContains(t, err, "standalone services cannot be imported from a repository")
	_, err = fixture.service.ImportStackSource(t.Context(), "0", request)
	require.ErrorIs(t, err, common.ErrBadRequest)
	require.ErrorContains(t, err, "standalone services cannot be imported from a repository")
}

func TestProjectRepositoryImportRejectsSwarmCDBundle(t *testing.T) {
	fixture := setupGitOpsBackupTestService(t)
	pushRemoteCommit(t, fixture.remote, fixture.repoURL, "Mixed workload sources", map[string]string{
		"swarm-app/compose/compose.yml": "version: '3.8'\nservices: {app: {image: busybox}}\n",
		"projects/demo/compose.yml":     "services: {app: {image: busybox}}\n",
	})
	request := types.GitComposeSourceImportRequest{
		RepositoryID: "repo-backup", Branch: "main", ComposePath: "swarm-app/compose/compose.yml", ProjectName: "swarm-app",
	}
	_, err := fixture.service.ImportComposeSource(t.Context(), "0", request, types.SystemUser)
	require.ErrorIs(t, err, common.ErrBadRequest)
	require.NoDirExists(t, filepath.Join(fixture.projectsDir, "swarm-app"))
}

func TestProjectRepositoryImportSavesIncludeWithLocalBackingFiles(t *testing.T) {
	fixture := setupGitOpsBackupTestService(t)
	pushRemoteCommit(t, fixture.remote, fixture.repoURL, "Project with isolated include environment", map[string]string{
		"projects/demo/compose.yml": `include:
  - path: component/source.yml
    project_directory: runtime
    env_file: variables/include.env
`,
		"projects/demo/variables/include.env": "RUNTIME_ENV=app.env\n",
		"projects/demo/component/source.yml":  "services: {app: {image: busybox, env_file: ['${RUNTIME_ENV:?}']}}\n",
		"projects/demo/runtime/app.env":       "FIXTURE_VALUE=works\n",
	})
	request := types.GitComposeSourceImportRequest{
		RepositoryID: "repo-backup", Branch: "main", ComposePath: "projects/demo/compose.yml", ProjectName: "repo-includes",
	}
	project, err := fixture.service.ImportComposeSource(t.Context(), "0", request, types.SystemUser)
	require.NoError(t, err)
	require.Equal(t, "repo-includes", project.Name)
	root := filepath.Join(fixture.projectsDir, project.Name)
	backing, err := os.ReadFile(filepath.Join(root, "runtime", "app.env"))
	require.NoError(t, err)
	require.Equal(t, "FIXTURE_VALUE=works\n", string(backing))
}

func TestProjectRepositoryImportPreservesExplicitEnvironmentFile(t *testing.T) {
	fixture := setupGitOpsBackupTestService(t)
	const compose = `# Camera source
services:
  camera:
    image: busybox:${IMAGE_TAG:?}
    env_file: [project.env]
    secrets: [token]
secrets:
  token:
    file: ${TOKEN_FILE:?}
`
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	require.NoError(t, fixture.service.settingsService.UpdateSetting(t.Context(),
		"swarmSopsAgeRecipients", identity.Recipient().String()))
	pushRemoteCommit(t, fixture.remote, fixture.repoURL, "Project with a reserved environment path", map[string]string{
		"projects/camera/compose.yml":   compose,
		"projects/camera/project.env":   "CAMERA_PORT=8123\n",
		"projects/camera/.env":          "IMAGE_TAG=1.37\nTOKEN_FILE=private/token\n",
		"projects/camera/private/token": "qa-disposable",
	})
	request := types.GitComposeSourceImportRequest{
		RepositoryID: "repo-backup", Branch: "main", ComposePath: "projects/camera/compose.yml", ProjectName: "camera",
	}
	review, err := fixture.service.ReviewComposeSource(t.Context(), "0", request)
	require.NoError(t, err)
	require.NotEmpty(t, review.Revision)
	require.Empty(t, review.Outstanding)
	request.ReviewRevision = review.Revision
	project, err := fixture.service.ImportComposeSource(t.Context(), "0", request, types.SystemUser)
	require.NoError(t, err)
	require.False(t, project.MatchedObserved)

	root := filepath.Join(fixture.projectsDir, "camera")
	backing, err := os.ReadFile(filepath.Join(root, "project.env"))
	require.NoError(t, err)
	require.Equal(t, "CAMERA_PORT=8123\n", string(backing))
	source, err := os.ReadFile(filepath.Join(root, "compose.yaml"))
	require.NoError(t, err)
	require.Equal(t, compose, string(source))
	protectedPath := filepath.Join(root, "private", "token")
	ciphertext, err := os.ReadFile(protectedPath)
	require.NoError(t, err)
	require.True(t, libswarm.IsEncryptedSourceFile(ciphertext, protectedPath))
	require.NotContains(t, string(ciphertext), "qa-disposable")
	loaded, err := projects.LoadComposeProject(t.Context(), projects.LoadOptions{
		ProjectsDirectory: fixture.projectsDir, ComposeFile: filepath.Join(root, "compose.yaml"),
		ProjectName: project.Name,
	})
	require.NoError(t, err)
	require.Equal(t, "camera", loaded.Name)
	camera, ok := loaded.Services["camera"]
	require.True(t, ok)
	require.Equal(t, "busybox:1.37", camera.Image)
	require.Equal(t, "8123", *camera.Environment["CAMERA_PORT"])
	require.Equal(t, protectedPath, loaded.Secrets["token"].File)
}

func TestProjectRepositoryImportTargetsOnlyTheSelectedProjectHost(t *testing.T) {
	fixture := setupGitOpsBackupTestService(t)
	request := types.GitComposeSourceImportRequest{
		RepositoryID: "repo-backup", Branch: "main", ComposePath: "projects/demo/compose.yml", ProjectName: "demo",
	}
	for _, host := range []string{"host-a", "host-b"} {
		require.NoError(t, fixture.db.Create(&environment.Environment{
			BaseModel: database.BaseModel{ID: host}, Name: host, Enabled: true,
		}).Error)
	}
	transport := &projectImportTestTransport{t: t, request: request}
	fixture.service.projectImportTransport = transport
	result, err := fixture.service.ImportComposeSource(t.Context(), "host-b", request, types.SystemUser)
	require.NoError(t, err)
	require.Equal(t, &types.GitComposeSourceImportResponse{ID: "host-b-project", Name: "demo"}, result)
	require.Equal(t, []string{"sync:host-b", "import:host-b"}, transport.calls)
	require.NoDirExists(t, filepath.Join(fixture.projectsDir, "demo"))
}

func (p *projectImportTestTransport) SyncRepositoriesToEnvironment(_ context.Context, id string) error {
	p.calls = append(p.calls, "sync:"+id)
	return nil
}

func (p *projectImportTestTransport) ProxyJSONRequest(_ context.Context, id, method, path string, body []byte, result any) error {
	p.calls = append(p.calls, "import:"+id)
	require.Equal(p.t, http.MethodPost, method)
	require.Equal(p.t, "/api/agents/0/gitops/compose-source", path)
	var request types.GitComposeSourceImportRequest
	require.NoError(p.t, json.Unmarshal(body, &request))
	require.Equal(p.t, p.request, request)
	*result.(*types.ApiResponse[types.GitComposeSourceImportResponse]) = types.ApiResponse[types.GitComposeSourceImportResponse]{
		Success: true, Data: types.GitComposeSourceImportResponse{ID: id + "-project", Name: "demo"},
	}
	return nil
}

func TestProjectRepositoryImportRejectsAmbiguousObservedProject(t *testing.T) {
	fixture := setupGitOpsBackupTestService(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"Id":"first","Labels":{"com.docker.compose.project":"demo","com.docker.compose.service":"web",
			 "com.docker.compose.project.working_dir":"/srv/a","com.docker.compose.project.config_files":"/srv/a/compose.yaml"}},
			{"Id":"second","Labels":{"com.docker.compose.project":"demo","com.docker.compose.service":"other",
			 "com.docker.compose.project.working_dir":"/srv/b","com.docker.compose.project.config_files":"/srv/b/compose.yaml"}}
		]`))
	})
	pushRemoteCommit(t, fixture.remote, fixture.repoURL, "Project source", map[string]string{
		"projects/demo/compose.yml": "services: {web: {image: busybox}}\n",
	})
	_, err := fixture.service.ImportComposeSource(t.Context(), "0", types.GitComposeSourceImportRequest{
		RepositoryID: "repo-backup", Branch: "main", ComposePath: "projects/demo/compose.yml", ProjectName: "demo",
	}, types.SystemUser)
	require.ErrorIs(t, err, common.ErrConflict)
	require.NoDirExists(t, filepath.Join(fixture.projectsDir, "demo"))
}
