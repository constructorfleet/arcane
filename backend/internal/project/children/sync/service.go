package sync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"kit.getarcane.app"
	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	ProjectFilesUpdate struct {
		ComposeContent    *string
		EnvContent        *string
		OverrideContent   *string
		ProjectPath       string
		ProjectName       string
		ProjectsDirectory string
		ProjectRoot       string
		ComposeFileName   string
	}

	GitSyncEnvUpdate struct {
		gitEnvContent *string
		// EffectiveContent is the merged .env content, or nil when none is kept.
		EffectiveContent *string
		State            projects.ProjectEnvState
	}
)

func PersistEffectiveEnvContent(ctx context.Context, projectPath, projectsDirectory, envContent string) error {
	entry, err := (acfs.Host{}).Stat(ctx, filepath.Join(projectPath, projects.EffectiveEnvFileName), acfstypes.StatOptions{FollowFinal: true})
	if err == nil && entry.IsDirectory {
		return errors.New("cannot save environment: .env is a directory")
	}
	state, err := projects.ReadProjectEnvState(ctx, projectPath)
	if err != nil {
		return fmt.Errorf("read project env state: %w", err)
	}
	return projects.WriteManagedEnvFile(ctx, projectsDirectory, projectPath, projects.EffectiveEnvFileName, state.EffectiveUnreadable, envContent)
}

func effectiveEnvContentForUpdate(ctx context.Context, projectPath string, envContent *string) (*string, error) {
	if envContent != nil {
		return envContent, nil
	}
	state, err := projects.ReadProjectEnvState(ctx, projectPath)
	if err != nil || !state.HasEffective {
		return nil, err
	}
	return &state.DirectContent, nil
}

func PersistUpdatedProjectFiles(ctx context.Context, req ProjectFilesUpdate) error {
	if req.ComposeContent == nil && req.OverrideContent == nil {
		if req.EnvContent != nil {
			return PersistEffectiveEnvContent(ctx, req.ProjectPath, req.ProjectRoot, *req.EnvContent)
		}
		return nil
	}

	baseContent, _, err := kit.Ternary(req.ComposeContent != nil, func() (string, string, error) {
		return *req.ComposeContent, "", nil
	}, func() (string, string, error) {
		return projects.ReadProjectFiles(ctx, req.ProjectPath, "")
	})()
	if err != nil {
		return fmt.Errorf("failed to read project files: %w", err)
	}
	effectiveEnvContent, err := effectiveEnvContentForUpdate(ctx, req.ProjectPath, req.EnvContent)
	if err != nil {
		return fmt.Errorf("invalid compose file: %w", err)
	}
	valOverride, valOverrideName := projects.ResolveEffectiveOverrideForValidation(ctx, req.ProjectPath, req.OverrideContent)
	if validateErr := projects.ValidateComposeContentForUpdate(ctx, projects.ValidateComposeRequest{
		ProjectsDirectory: req.ProjectsDirectory,
		ProjectPath:       req.ProjectPath,
		ProjectName:       req.ProjectName,
		ComposeContent:    baseContent,
		EnvContent:        effectiveEnvContent,
		OverrideContent:   valOverride,
		OverrideFileName:  valOverrideName,
	}); validateErr != nil {
		return fmt.Errorf("invalid compose file: %w", validateErr)
	}

	// The env is persisted first so WriteComposeFile targets the COMPOSE_FILE
	// base the updated .env selects. A non-nil composeContent is an explicit
	// submission and is always written.
	if req.EnvContent != nil {
		if persistErr := PersistEffectiveEnvContent(ctx, req.ProjectPath, req.ProjectRoot, *req.EnvContent); persistErr != nil {
			return fmt.Errorf("failed to save project files: %w", persistErr)
		}
	}
	if req.ComposeContent != nil {
		if writeErr := projects.WriteComposeFile(ctx, projects.ComposeFileWrite{
			ProjectsRoot:       req.ProjectRoot,
			GlobalEnvDirectory: req.ProjectsDirectory,
			DirPath:            req.ProjectPath,
			Content:            *req.ComposeContent,
			FileName:           req.ComposeFileName,
		}); writeErr != nil {
			return fmt.Errorf("failed to save project files: %w", writeErr)
		}
	}
	if overrideErr := projects.ApplyOverrideFileChange(ctx, req.ProjectRoot, req.ProjectPath, req.OverrideContent); overrideErr != nil {
		return fmt.Errorf("failed to save project files: %w", overrideErr)
	}
	return nil
}

func PrepareGitSyncEnvUpdate(ctx context.Context, projectPath string, gitEnvContent *string) (GitSyncEnvUpdate, error) {
	state, err := projects.ReadProjectEnvState(ctx, projectPath)
	if err != nil {
		return GitSyncEnvUpdate{}, fmt.Errorf("read project env state: %w", err)
	}

	if gitEnvContent == nil {
		return GitSyncEnvUpdate{
			State:            state,
			EffectiveContent: kit.Ternary(state.HasEffective, &state.DirectContent, nil),
		}, nil
	}

	// A repository pull can keep local edits by comparing the current .env
	// with the previous Git revision. Compose only consumes the resulting .env.
	var changes string
	if state.HasEffective {
		if state.HasGitSource {
			changes, err = projects.BuildOverrideEnvContent(state.GitContent, state.DirectContent)
		} else {
			changes, err = projects.BuildAdditiveOverrideEnvContent(*gitEnvContent, state.DirectContent)
		}
	}
	if err != nil {
		return GitSyncEnvUpdate{}, fmt.Errorf("compare project environment with Git: %w", err)
	}
	effectiveContent, err := projects.BuildEffectiveEnvContent(*gitEnvContent, changes)
	if err != nil {
		return GitSyncEnvUpdate{}, fmt.Errorf("build effective env content: %w", err)
	}
	return GitSyncEnvUpdate{
		State:            state,
		gitEnvContent:    gitEnvContent,
		EffectiveContent: &effectiveContent,
	}, nil
}

func PersistGitSyncEnvFiles(ctx context.Context, projectPath, projectsDirectory string, update GitSyncEnvUpdate) error {
	if update.gitEnvContent == nil {
		if update.State.HasGitSource {
			if err := projects.RemoveProjectFile(ctx, projectsDirectory, projectPath, projects.GitSourceEnvFileName); err != nil {
				return err
			}
		}
		if update.EffectiveContent != nil {
			return projects.WriteManagedEnvFile(ctx, projectsDirectory, projectPath, projects.EffectiveEnvFileName, update.State.EffectiveUnreadable, kit.FromPtr(update.EffectiveContent))
		}
		if update.State.EffectiveUnreadable {
			slog.WarnContext(ctx, "skipping permission-locked .env file; leaving it untouched", "projectPath", projectPath)
			return nil
		}
		return nil
	}

	if update.EffectiveContent == nil {
		return errors.New("missing effective env content for git sync update")
	}

	if err := projects.WriteManagedEnvFile(ctx, projectsDirectory, projectPath, projects.EffectiveEnvFileName, update.State.EffectiveUnreadable, *update.EffectiveContent); err != nil {
		return err
	}
	return projects.WriteManagedEnvFile(ctx, projectsDirectory, projectPath, projects.GitSourceEnvFileName, update.State.GitSourceUnreadable, *update.gitEnvContent)
}

func ApplyGitSyncEnv(ctx context.Context, projectPath, projectsDirectory string, gitEnvContent *string) (before, after string, err error) {
	update, err := PrepareGitSyncEnvUpdate(ctx, projectPath, gitEnvContent)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve git env state: %w", err)
	}
	if persistErr := PersistGitSyncEnvFiles(ctx, projectPath, projectsDirectory, update); persistErr != nil {
		return "", "", fmt.Errorf("failed to sync git env files: %w", persistErr)
	}
	return update.State.DirectContent, kit.FromPtr(update.EffectiveContent), nil
}

func LoadComposeMetadata(
	ctx context.Context,
	cache types.ComposeCache[types.ComposeIdentity],
	dirPath, dirName, projectsDirectory string,
	autoInjectEnv bool,
	pathMapper *projects.PathMapper,
) (types.ComposeIdentity, error) {
	normName := projects.NormalizeProjectName(dirName)
	composeFile, err := projects.DetectComposeFile(ctx, projectsDirectory, dirPath)
	if err != nil {
		return types.ComposeIdentity{ResolvedProjectName: normName}, err
	}
	fingerprint := fmt.Sprintf("%q|%q|%q|%t|%#v", composeFile, normName, projectsDirectory, autoInjectEnv, pathMapper)
	if cached, ok := cache.Get(ctx, dirPath, fingerprint); ok {
		return cached, nil
	}

	// Load unnamed first so COMPOSE_PROJECT_NAME from .env wins; fall back to
	// the normalized directory name when that fails.
	dependencies := types.ComposeDependencies{}
	loadedAt := time.Now()
	proj, loadErr := projects.LoadComposeProject(ctx, projects.LoadOptions{
		ComposeFile:       composeFile,
		ProjectsDirectory: projectsDirectory,
		AutoInjectEnv:     autoInjectEnv,
		PathMapper:        pathMapper,
		Dependencies:      &dependencies,
	})
	if loadErr != nil {
		dependencies = types.ComposeDependencies{}
		proj, err = projects.LoadComposeProject(ctx, projects.LoadOptions{
			ComposeFile:       composeFile,
			ProjectName:       normName,
			ProjectsDirectory: projectsDirectory,
			AutoInjectEnv:     autoInjectEnv,
			PathMapper:        pathMapper,
			Dependencies:      &dependencies,
		})
		if err != nil {
			return types.ComposeIdentity{ResolvedProjectName: normName}, err
		}
	}
	meta := types.ComposeIdentity{
		ServiceCount:        len(proj.Services),
		ResolvedProjectName: cmp.Or(proj.Name, normName),
		// Keep a COMPOSE_PROJECT_NAME override so containers match.
		ComposeProjectName:  kit.Ternary(proj.Name != "" && proj.Name != normName, new(proj.Name), nil),
		ExplicitProjectName: loadErr == nil && proj.Name != "" && proj.Name != normName,
	}

	if composeFiles, envFiles, ok := projects.ComposeCacheDependencies(ctx, proj, dependencies, composeFile, projectsDirectory, autoInjectEnv); ok {
		if setErr := cache.Set(ctx, dirPath, fingerprint, dirPath, projectsDirectory, composeFile, composeFiles, envFiles, loadedAt, meta); setErr != nil {
			slog.DebugContext(ctx, "failed to cache compose metadata", "path", dirPath, "error", setErr)
		}
	}
	return meta, nil
}
