package stacks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/swarm"
	"github.com/moby/moby/client"
	"go.yaml.in/yaml/v4"

	"kit.getarcane.app"
	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"
	kitfs "kit.getarcane.app/fs"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/internal/gitrepo"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/pkg/agent"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/arcane/v3/pkg/projects"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
	"getarcane.dev/types/v3"
)

type (
	independentServiceSourceKey struct{}
	clusterSourceScopeKey       struct{}

	Service struct {
		findExecutor     func(context.Context, string) (string, error)
		resolveCluster   func(context.Context, string) (string, error)
		environments     *environment.EnvironmentService
		gitRepositories  *gitrepo.GitRepositoryService
		kv               *kv.KVService
		scheduler        types.DynamicScheduler
		docker           *dockerInternal.DockerClientService
		ensureManager    func(ctx context.Context) error
		listTasks        func(ctx context.Context, filters client.Filters, params pagination.QueryParams) ([]types.SwarmTaskSummary, pagination.Response, error)
		paginateServices func(ctx context.Context, services []swarm.Service, params pagination.QueryParams) ([]types.SwarmServiceSummary, pagination.Response, error)
		registryAuth     func(ctx context.Context, imageRef string) (string, error)
		settingsService  *settings.SettingsService
		db               *database.DB
		sourceMu         sync.Mutex
		sopsKeyMu        sync.Mutex
		agentMode        bool
	}

	ServiceParams struct {
		FindExecutor     func(context.Context, string) (string, error)
		ResolveCluster   func(context.Context, string) (string, error)
		DB               *database.DB
		Environments     *environment.EnvironmentService
		GitRepositories  *gitrepo.GitRepositoryService
		KV               *kv.KVService
		Scheduler        types.DynamicScheduler
		DockerService    *dockerInternal.DockerClientService
		EnsureManager    func(ctx context.Context) error
		ListTasks        func(ctx context.Context, filters client.Filters, params pagination.QueryParams) ([]types.SwarmTaskSummary, pagination.Response, error)
		PaginateServices func(ctx context.Context, services []swarm.Service, params pagination.QueryParams) ([]types.SwarmServiceSummary, pagination.Response, error)
		RegistryAuth     func(ctx context.Context, imageRef string) (string, error)
		SettingsService  *settings.SettingsService
		AgentMode        bool
	}

	StackSourceUpdate struct {
		Submitted map[string]bool
		Source    types.SwarmStackSource
	}
)

const (
	defaultSwarmStackSourceRootDir = "/app/data/swarm/sources"
	swarmStackComposeFilename      = "compose.yaml"
	swarmStackOverrideFilename     = "compose.override.yaml"
	swarmStackEnvFilename          = ".env"
)

var (
	stackPagination = pagination.Config[types.SwarmStackSummary]{
		SearchAccessors: []pagination.SearchAccessor[types.SwarmStackSummary]{
			func(stack types.SwarmStackSummary) (string, error) { return stack.Name, nil },
			func(stack types.SwarmStackSummary) (string, error) { return stack.Namespace, nil },
		},
		SortBindings: []pagination.SortBinding[types.SwarmStackSummary]{
			{Key: "name", Fn: func(a, b types.SwarmStackSummary) int { return strings.Compare(a.Name, b.Name) }},
			{Key: "services", Fn: func(a, b types.SwarmStackSummary) int { return cmp.Compare(a.Services, b.Services) }},
			{Key: "created", Fn: func(a, b types.SwarmStackSummary) int { return a.CreatedAt.Compare(b.CreatedAt) }},
			{Key: "updated", Fn: func(a, b types.SwarmStackSummary) int { return a.UpdatedAt.Compare(b.UpdatedAt) }},
		},
	}

	deployStackAfterSourceUpdate = func(s *Service, ctx context.Context, environmentID string, req types.SwarmStackDeployRequest) (*types.SwarmStackDeployResponse, error) {
		return s.applyStack(ctx, environmentID, req, false)
	}
)

func NewService(p ServiceParams) *Service {
	return &Service{
		db:               p.DB,
		agentMode:        p.AgentMode,
		findExecutor:     p.FindExecutor,
		resolveCluster:   p.ResolveCluster,
		environments:     p.Environments,
		gitRepositories:  p.GitRepositories,
		kv:               p.KV,
		scheduler:        p.Scheduler,
		docker:           p.DockerService,
		ensureManager:    p.EnsureManager,
		listTasks:        p.ListTasks,
		paginateServices: p.PaginateServices,
		registryAuth:     p.RegistryAuth,
		settingsService:  p.SettingsService,
	}
}

func stackTaskCounts(services []swarm.Service) (*uint64, *uint64) {
	var running, desired uint64
	for _, service := range services {
		if service.ServiceStatus == nil {
			return nil, nil
		}
		running += service.ServiceStatus.RunningTasks
		desired += service.ServiceStatus.DesiredTasks
	}
	return new(running), new(desired)
}

func (s *Service) ListStacksPaginated(ctx context.Context, environmentID string, params pagination.QueryParams) ([]types.SwarmStackSummary, pagination.Response, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, pagination.Response{}, scopeErr
	}
	if cluster, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote {
		var running types.Paginated[types.SwarmStackSummary]
		if err := s.environments.ProxyJSONRequest(ctx, environmentID, http.MethodGet, "/api/agents/0/swarm/stacks?start=0&limit=-1", nil, &running); err != nil {
			return nil, pagination.Response{}, err
		}
		persisted, err := s.listPersistedStackSources(ctx, environmentID)
		if err != nil {
			return nil, pagination.Response{}, err
		}
		items := running.Data
		for i, item := range items {
			_, items[i].HasSource = persisted[item.Name]
			delete(persisted, item.Name)
		}
		for _, item := range persisted {
			item.ClusterID = cluster
			items = append(items, item)
		}
		result := stackPagination.SearchOrderAndPaginate(items, params)
		return result.Items, pagination.BuildResponse(result.TotalCount, result.TotalAvailable, params), nil
	}

	if err := s.ensureManager(ctx); err != nil {
		return nil, pagination.Response{}, err
	}

	servicesResult, err := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ServiceListResult, error) {
		return dockerClient.ServiceList(ctx, client.ServiceListOptions{Status: true})
	})
	if err != nil {
		return nil, pagination.Response{}, fmt.Errorf("failed to list swarm services: %w", err)
	}
	services := servicesResult.Items

	infoResult, err := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.SystemInfoResult, error) {
		return dockerClient.Info(ctx, client.InfoOptions{})
	})
	if err != nil {
		return nil, pagination.Response{}, fmt.Errorf("failed to get Docker info: %w", err)
	}

	stacks := make(map[string]*types.SwarmStackSummary)
	membersByStack := make(map[string][]swarm.Service)
	for _, service := range services {
		stackName := service.Spec.Labels[types.SwarmStackNamespaceLabel]
		if stackName == "" {
			continue
		}
		membersByStack[stackName] = append(membersByStack[stackName], service)

		entry, exists := stacks[stackName]
		if !exists {
			stacks[stackName] = &types.SwarmStackSummary{
				ID:        stackName,
				Name:      stackName,
				Namespace: stackName,
				Services:  1,
				CreatedAt: service.CreatedAt,
				UpdatedAt: service.UpdatedAt,
				ClusterID: kit.FromPtr(infoResult.Info.Swarm.Cluster).ID,
			}
			continue
		}

		entry.Services++
		if service.CreatedAt.Before(entry.CreatedAt) {
			entry.CreatedAt = service.CreatedAt
		}
		if service.UpdatedAt.After(entry.UpdatedAt) {
			entry.UpdatedAt = service.UpdatedAt
		}
	}

	persistedStacks, err := s.listPersistedStackSources(ctx, environmentID)
	if err != nil {
		return nil, pagination.Response{}, err
	}
	for stackName, persisted := range persistedStacks {
		if entry, exists := stacks[stackName]; exists {
			entry.HasSource = true
			continue
		}
		stacks[stackName] = new(persisted)
	}

	items := make([]types.SwarmStackSummary, 0, len(stacks))
	for _, stack := range stacks {
		stack.RunningTasks, stack.DesiredTasks = stackTaskCounts(membersByStack[stack.Name])
		items = append(items, *stack)
	}

	result := stackPagination.SearchOrderAndPaginate(items, params)
	paginationResp := pagination.BuildResponse(result.TotalCount, result.TotalAvailable, params)

	return result.Items, paginationResp, nil
}

func (s *Service) Aggregate(ctx context.Context, params pagination.QueryParams) (types.Paginated[types.SwarmStackSummary], error) {
	collection, err := httpx.CollectEnvironments[types.Paginated[types.SwarmStackSummary]](ctx, url.Values{"start": {"0"}, "limit": {"-1"}})
	if err != nil {
		return types.Paginated[types.SwarmStackSummary]{}, err
	}

	sourced := map[string]bool{}
	for _, result := range collection.Results {
		for _, item := range result.Value.Data {
			if item.ClusterID != "" && item.HasSource {
				sourced[item.ClusterID+"/"+item.Name] = true
			}
		}
	}
	listed := map[string]bool{}
	pages := make([]pagination.EnvironmentPage[types.SwarmStackSummary], 0, len(collection.Results))
	for _, result := range collection.Results {
		items := slices.DeleteFunc(slices.Clone(result.Value.Data), func(item types.SwarmStackSummary) bool {
			key := item.ClusterID + "/" + item.Name
			if item.ClusterID == "" {
				return false
			}
			if (sourced[key] && !item.HasSource) || listed[key] {
				return true
			}
			listed[key] = true
			return false
		})
		pages = append(pages, pagination.EnvironmentPage[types.SwarmStackSummary]{
			Environment:    result.Environment,
			Items:          items,
			TotalAvailable: max(cmp.Or(result.Value.Pagination.GrandTotalItems, result.Value.Pagination.TotalItems)-int64(len(result.Value.Data)-len(items)), int64(len(items))),
		})
	}
	data, resp := pagination.MergeEnvironmentPages(stackPagination, pages, params)

	return types.Paginated[types.SwarmStackSummary]{
		Success:            true,
		Data:               data,
		Pagination:         handlerutil.PaginationResponse(resp),
		FailedEnvironments: collection.Failures,
	}, nil
}

func IndependentServiceSource(ctx context.Context, enabled bool) context.Context {
	if enabled {
		return context.WithValue(ctx, independentServiceSourceKey{}, true)
	}
	return ctx
}

func independentServiceSource(ctx context.Context) bool {
	enabled, _ := ctx.Value(independentServiceSourceKey{}).(bool)
	return enabled
}

func sourceOwnerLabel(ctx context.Context) string {
	if independentServiceSource(ctx) {
		return types.SwarmServiceSourceLabel
	}
	return types.SwarmStackNamespaceLabel
}

func (s *Service) DeployStack(ctx context.Context, environmentID string, req types.SwarmStackDeployRequest) (*types.SwarmStackDeployResponse, error) {
	return s.applyStack(ctx, environmentID, req, true)
}

func (s *Service) applyStack(ctx context.Context, environmentID string, req types.SwarmStackDeployRequest, save bool) (*types.SwarmStackDeployResponse, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	ctx, keyErr := s.clusterSOPS(ctx)
	if keyErr != nil {
		return nil, keyErr
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()

	if save {
		store, err := s.sourceStore(ctx, environmentID)
		if err != nil {
			return nil, err
		}
		if refreshErr := store.refresh(ctx); refreshErr != nil {
			return nil, refreshErr
		}
	}

	stackName := strings.TrimSpace(req.Name)
	if stackName == "" {
		return nil, errors.New("stack name is required")
	}

	if err := s.checkInputBindings(ctx, environmentID, stackName, nil, nil); err != nil {
		return nil, err
	}

	_, stackSourceDir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, stackName)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve swarm stack source layout: %w", err)
	}

	composePath, err := stackComposePath(ctx, stackSourceDir, req.ComposePath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve swarm stack source layout: %w", err)
	}
	overridePath := path.Join(path.Dir(composePath), swarmStackOverrideFilename)
	envPath := path.Join(path.Dir(composePath), swarmStackEnvFilename)
	overrideContent := reservedFileContent(req.OverrideContent, overridePath, req.Files)
	envContent := reservedFileContent(req.EnvContent, envPath, req.Files)
	if req.KeepSavedEnv && envContent == "" {
		if envContent, err = readStackEnvContent(ctx, stackSourceDir, envPath); err != nil {
			return nil, err
		}
	}
	sharedVariables, err := s.sharedStackInputs(ctx)
	if err != nil {
		return nil, err
	}
	source := types.SwarmStackSource{
		ComposePath: composePath, ComposeContent: req.ComposeContent,
		OverrideContent: overrideContent, EnvContent: envContent, Files: req.Files,
	}
	if save {
		if upsertErr := s.upsertStackSource(ctx, environmentID, stackName, &source); upsertErr != nil {
			return nil, fmt.Errorf("failed to persist swarm stack source: %w", upsertErr)
		}
	}

	req.Name = stackName
	req.ComposePath = composePath
	req.OverrideContent = overrideContent
	req.EnvContent = envContent
	permissions, _ := middleware.PermissionsFromContext(ctx)
	adoptService := permissions.Allows(authz.PermSwarmServicesUpdate, environmentID)
	clusterID, remote := ctx.Value(clusterSourceScopeKey{}).(string)
	if remote && save {
		saved, loadErr := s.GetStackSource(ctx, environmentID, stackName)
		if loadErr != nil {
			return nil, loadErr
		}
		req.Files = saved.Files
	}
	execution := stackExecution{
		ClusterID: clusterID, Source: req, SharedVariables: sharedVariables,
		IndependentService: independentServiceSource(ctx), AllowServiceAdoption: adoptService,
	}
	if remote {
		if dispatchErr := s.dispatchStackExecution(ctx, environmentID, execution); dispatchErr != nil {
			return nil, dispatchErr
		}
		return &types.SwarmStackDeployResponse{Name: stackName}, nil
	}

	workingDir := req.WorkingDir
	var bundleRoot string
	if workingDir == "" || len(req.Files) > 0 {
		bundleRoot = stackSourceDir
		workingDir = filepath.Join(stackSourceDir, filepath.FromSlash(path.Dir(composePath)))
	}

	if applyErr := s.applyStackToDocker(ctx, environmentID, execution, workingDir, bundleRoot); applyErr != nil {
		return nil, applyErr
	}
	return &types.SwarmStackDeployResponse{Name: stackName}, nil
}

func (s *Service) applyStackToDocker(
	ctx context.Context, environmentID string, execution stackExecution, workingDir, bundleRoot string,
) error {
	req := execution.Source
	if err := s.ensureManager(ctx); err != nil {
		return err
	}
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return fmt.Errorf("failed to connect to Docker: %w", err)
	}

	pm := projects.NewPathMapperForConfiguredDirectory(
		ctx,
		s.settingsService.GetStringSetting(ctx, "swarmStackSourcesDirectory"),
		defaultSwarmStackSourceRootDir,
		dockerClient,
	)

	if deployStackErr := libswarm.DeployStack(ctx, dockerClient, libswarm.StackDeployOptions{
		SharedVariables:      execution.SharedVariables,
		Name:                 req.Name,
		ComposeContent:       req.ComposeContent,
		OverrideContent:      req.OverrideContent,
		EnvContent:           req.EnvContent,
		WithRegistryAuth:     req.WithRegistryAuth,
		RegistryAuthForImage: s.registryAuth,
		CheckDependencies: func(ctx context.Context, dependencies []string) error {
			return s.checkStackDependencies(ctx, dockerClient, environmentID, req.Name, dependencies, execution)
		},
		AllowServiceAdoption: execution.AllowServiceAdoption,
		IndependentService:   independentServiceSource(ctx),
		Prune:                req.Prune,
		ResolveImage:         req.ResolveImage,
		WorkingDir:           workingDir,
		BundleRoot:           bundleRoot,
		PathMapper:           pm,
	}); deployStackErr != nil {
		if _, ok := errors.AsType[*workerReadinessRequired](deployStackErr); ok {
			return deployStackErr
		}
		var pending *dependencyPending
		if errors.As(deployStackErr, &pending) {
			return common.Classify(common.ErrConflict, deployStackErr)
		}
		return classifySwarmStackError(deployStackErr, execution.SharedVariables)
	}

	return nil
}

func (s *Service) GetStack(ctx context.Context, environmentID, stackName string) (*types.SwarmStackInspect, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	if _, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote {
		var response types.ApiResponse[types.SwarmStackInspect]
		endpoint := "/api/agents/0/swarm/stacks/" + url.PathEscape(stackName)
		err := s.environments.ProxyJSONRequest(ctx, environmentID, http.MethodGet, endpoint, nil, &response)
		if err == nil {
			return &response.Data, nil
		}
		if status, ok := errors.AsType[*agent.StatusError](err); !ok || status.StatusCode != http.StatusNotFound {
			return nil, err
		}
		persisted, err := s.getPersistedStackSourceSummary(ctx, environmentID, stackName)
		if err != nil {
			return nil, err
		}
		return &types.SwarmStackInspect{
			Name: persisted.Name, Namespace: persisted.Namespace, Services: persisted.Services,
			CreatedAt: persisted.CreatedAt, UpdatedAt: persisted.UpdatedAt,
		}, nil
	}

	if err := s.ensureManager(ctx); err != nil {
		return nil, err
	}

	services, err := s.listStackServicesRaw(ctx, stackName)
	if err != nil {
		return nil, err
	}
	if len(services) == 0 {
		persisted, persistedErr := s.getPersistedStackSourceSummary(ctx, environmentID, stackName)
		if persistedErr != nil {
			return nil, persistedErr
		}

		return &types.SwarmStackInspect{
			Name:      persisted.Name,
			Namespace: persisted.Namespace,
			Services:  persisted.Services,
			CreatedAt: persisted.CreatedAt,
			UpdatedAt: persisted.UpdatedAt,
		}, nil
	}

	createdAt := services[0].CreatedAt
	updatedAt := services[0].UpdatedAt
	for _, service := range services[1:] {
		if service.CreatedAt.Before(createdAt) {
			createdAt = service.CreatedAt
		}
		if service.UpdatedAt.After(updatedAt) {
			updatedAt = service.UpdatedAt
		}
	}

	running, desired := stackTaskCounts(services)
	return &types.SwarmStackInspect{
		Name:         stackName,
		Namespace:    stackName,
		Services:     len(services),
		CreatedAt:    createdAt,
		UpdatedAt:    updatedAt,
		RunningTasks: running,
		DesiredTasks: desired,
	}, nil
}

func (s *Service) GetStackSource(ctx context.Context, environmentID, stackName string) (*types.SwarmStackSource, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	var keyErr error
	ctx, keyErr = s.clusterSOPS(ctx)
	if keyErr != nil {
		return nil, keyErr
	}
	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return nil, err
	}

	stackName = strings.TrimSpace(stackName)
	if stackName == "" {
		return nil, errors.New("stack name is required")
	}

	_, stackSourceDir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, stackName)
	if err != nil {
		return nil, err
	}

	composePath, err := stackComposePath(ctx, stackSourceDir, "")
	if err != nil {
		return nil, err
	}
	overridePath := path.Join(path.Dir(composePath), swarmStackOverrideFilename)
	envPath := path.Join(path.Dir(composePath), swarmStackEnvFilename)

	composeContent, err := acfs.Root{Path: stackSourceDir}.ReadFile(ctx, "/"+composePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errdefs.ErrNotFound
		}
		return nil, fmt.Errorf("failed to read swarm stack compose source: %w", err)
	}

	overrideContent := ""
	overrideBytes, err := acfs.Root{Path: stackSourceDir}.ReadFile(ctx, "/"+overridePath)
	if err == nil {
		overrideContent = string(overrideBytes)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("failed to read swarm stack override source: %w", err)
	}

	envContent, err := readStackEnvContent(ctx, stackSourceDir, envPath)
	if err != nil {
		return nil, err
	}

	var files []types.SwarmSyncFile
	_, err = acfs.Root{Path: stackSourceDir}.Walk(
		ctx,
		"/",
		acfstypes.WalkOptions{},
		func(entry acfstypes.Entry) error {
			if entry.IsDirectory || entry.IsSymlink {
				return nil
			}
			relativePath := strings.TrimPrefix(entry.Path, "/")
			if relativePath == composePath || relativePath == overridePath || relativePath == envPath {
				return nil
			}
			content, readFileErr := acfs.Root{Path: stackSourceDir}.ReadFile(ctx, entry.Path)
			if readFileErr != nil {
				return readFileErr
			}
			files = append(files, types.SwarmSyncFile{
				RelativePath: relativePath,
				Content:      content,
				NeedsSOPSKey: stackSecretNeedsKey(ctx, relativePath, content),
			})
			return nil
		},
	)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("failed to read additional swarm stack source files: %w", err)
	}

	return &types.SwarmStackSource{
		ServiceSource:   independentServiceSource(ctx),
		Name:            stackName,
		ComposeContent:  string(composeContent),
		ComposePath:     composePath,
		OverrideContent: overrideContent,
		EnvContent:      envContent,
		Files:           files,
	}, nil
}

func stackSecretNeedsKey(ctx context.Context, filename string, content []byte) bool {
	if !strings.HasPrefix(filename, "secrets/") || !libswarm.IsEncryptedSourceFile(content, filename) {
		return false
	}
	_, err := libswarm.DecryptSourceFileWithContext(ctx, content, filename)
	return err != nil
}

func (s *Service) ReadStackSourceSecret(ctx context.Context, environmentID, stackName, filename string) (*types.SwarmSyncFile, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	var keyErr error
	ctx, keyErr = s.clusterSOPS(ctx)
	if keyErr != nil {
		return nil, keyErr
	}
	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return nil, err
	}

	isConfig := strings.HasPrefix(filename, "files/")
	if path.Clean(filename) != filename || (!isConfig && !strings.HasPrefix(filename, "secrets/")) || strings.Contains(filename, `\`) {
		return nil, common.Classify(common.ErrBadRequest, errors.New("select a file under secrets/ or files/"))
	}
	root, directory, err := s.resolveSwarmStackSourceDir(ctx, environmentID, stackName)
	if err != nil {
		return nil, err
	}
	storage := acfs.Root{Path: root}
	logical, err := storage.LogicalPath(filepath.Join(directory, filepath.FromSlash(filename)))
	if err != nil {
		return nil, err
	}
	content, err := storage.ReadFile(ctx, logical)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errdefs.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if isConfig && !libswarm.IsEncryptedSourceFile(content, filename) {
		return nil, common.Classify(common.ErrBadRequest, errors.New("this config file is not SOPS-encrypted"))
	}
	plaintext, err := libswarm.DecryptSourceFileWithContext(ctx, content, filename)
	if err != nil {
		return nil, common.Classify(common.ErrBadRequest, err)
	}
	return &types.SwarmSyncFile{RelativePath: filename, Content: plaintext}, nil
}

// readStackEnvContent returns the stack's saved .env, or "" when none is saved, without reading its other files.
func readStackEnvContent(ctx context.Context, stackSourceDir, envPath string) (string, error) {
	envBytes, err := acfs.Root{Path: stackSourceDir}.ReadFile(ctx, "/"+envPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("failed to read swarm stack env source: %w", err)
	}
	return string(envBytes), nil
}

func (s *Service) CreateStackSource(ctx context.Context, environmentID, stackName string, source types.SwarmStackSource) (*types.SwarmStackSource, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	ctx, keyErr := s.clusterSOPS(ctx)
	if keyErr != nil {
		return nil, keyErr
	}
	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return nil, err
	}

	source.Name = strings.TrimSpace(stackName)
	source.ServiceSource = independentServiceSource(ctx)
	composePath, err := stackComposePath(ctx, "", cmp.Or(source.ComposePath, swarmStackComposeFilename))
	if err != nil {
		return nil, err
	}
	source.ComposePath = composePath
	composeDir := path.Dir(composePath)
	source.OverrideContent = reservedFileContent(source.OverrideContent, path.Join(composeDir, swarmStackOverrideFilename), source.Files)
	source.EnvContent = reservedFileContent(source.EnvContent, path.Join(composeDir, swarmStackEnvFilename), source.Files)
	if strings.TrimSpace(source.ComposeContent) == "" {
		return nil, errors.New("stack compose source is required")
	}
	rootDir, destination, err := s.resolveSwarmStackSourceDir(ctx, environmentID, source.Name)
	if err != nil {
		return nil, err
	}
	files, err := s.stackSourceFiles(ctx, &source, "")
	if err != nil {
		return nil, err
	}
	if mkdirErr := (acfs.Host{}).MkdirAll(ctx, rootDir, kitfs.DirPerm); mkdirErr != nil {
		return nil, mkdirErr
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	destinationName, err := filepath.Rel(rootDir, destination)
	if err != nil {
		return nil, err
	}
	if mkdirErr := root.MkdirAll(filepath.Dir(destinationName), kitfs.DirPerm); mkdirErr != nil {
		return nil, mkdirErr
	}

	// Publish the complete bundle in one rename. Concurrent creates cannot replace a populated bundle.
	staging, err := os.MkdirTemp(rootDir, ".pending-stack-source-")
	if err != nil {
		return nil, err
	}
	stagingName := filepath.Base(staging)
	defer func() {
		if cleanupErr := root.RemoveAll(stagingName); cleanupErr != nil {
			slog.WarnContext(ctx, "failed to remove staged swarm stack source", "error", cleanupErr)
		}
	}()
	if _, err = projects.WriteSyncedDirectory(ctx, rootDir, staging, files); err != nil {
		return nil, err
	}
	if err = root.Rename(stagingName, destinationName); err != nil {
		if _, statErr := root.Lstat(destinationName); statErr == nil {
			return nil, fmt.Errorf("stack %q: %w", source.Name, errdefs.ErrAlreadyExists)
		}
		return nil, err
	}
	if saveErr := store.save(ctx, destination, files); saveErr != nil {
		return nil, saveErr
	}
	return &source, nil
}

func (s *Service) UpdateStackSource(ctx context.Context, environmentID, stackName string, change StackSourceUpdate) (*types.SwarmStackSource, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return nil, err
	}

	stackName = strings.TrimSpace(stackName)
	if stackName == "" {
		return nil, errors.New("stack name is required")
	}

	previous, err := s.GetStackSource(ctx, environmentID, stackName)
	if err != nil && !errors.Is(err, errdefs.ErrNotFound) {
		return nil, err
	}

	current := kit.FromPtr(previous)
	composePath, err := stackComposePath(ctx, "", cmp.Or(change.Source.ComposePath, current.ComposePath, swarmStackComposeFilename))
	if err != nil {
		return nil, err
	}
	overridePath := path.Join(path.Dir(composePath), swarmStackOverrideFilename)
	envPath := path.Join(path.Dir(composePath), swarmStackEnvFilename)
	files := kit.Ternary(change.Submitted["files"], change.Source.Files, current.Files)
	source := types.SwarmStackSource{
		ServiceSource:   independentServiceSource(ctx),
		Name:            stackName,
		ComposePath:     composePath,
		ComposeContent:  kit.Ternary(change.Submitted["composeContent"], change.Source.ComposeContent, current.ComposeContent),
		OverrideContent: reservedFileContent(kit.Ternary(change.Submitted["overrideContent"], change.Source.OverrideContent, current.OverrideContent), overridePath, files),
		EnvContent:      reservedFileContent(kit.Ternary(change.Submitted["envContent"], change.Source.EnvContent, current.EnvContent), envPath, files),
		Files:           files,
	}
	if strings.TrimSpace(source.ComposeContent) == "" {
		return nil, errors.New("stack compose source is required")
	}

	if upsertStackSourceErr := s.upsertStackSource(ctx, environmentID, stackName, &source); upsertStackSourceErr != nil {
		return nil, upsertStackSourceErr
	}

	return &source, nil
}

func (s *Service) ListIndependentSources(ctx context.Context, environmentID string) ([]string, error) {
	states, err := s.listPersistedStackSources(IndependentServiceSource(ctx, true), environmentID)
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(states)), nil
}

func (s *Service) ListIndependentSourceSummaries(ctx context.Context, environmentID string) ([]types.SwarmServiceSummary, error) {
	states, err := s.listPersistedStackSources(IndependentServiceSource(ctx, true), environmentID)
	if err != nil {
		return nil, err
	}
	items := make([]types.SwarmServiceSummary, 0, len(states))
	for _, name := range slices.Sorted(maps.Keys(states)) {
		state := states[name]
		items = append(items, types.SwarmServiceSummary{
			ID:        "saved:" + name,
			Name:      name,
			CreatedAt: state.CreatedAt,
			UpdatedAt: state.UpdatedAt,
			SavedOnly: true,
		})
	}
	return items, nil
}

func (s *Service) listPersistedStackSources(ctx context.Context, environmentID string) (map[string]types.SwarmStackSummary, error) {
	if s.agentMode {
		return nil, nil
	}
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}
	ctx, unlock := s.lockSource(ctx)
	defer unlock()

	_, directories := s.stackSourceDirectories(ctx, environmentID)
	stacks := make(map[string]types.SwarmStackSummary)
	for _, directory := range directories {
		entries, err := (acfs.Root{Path: directory}).List(ctx, "/")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list swarm stack source directories: %w", err)
		}
		for _, entry := range entries {
			if !entry.IsDirectory {
				continue
			}
			if _, alreadyListed := stacks[entry.Name]; alreadyListed {
				continue
			}
			summary, summaryErr := s.buildPersistedStackSourceSummary(ctx, filepath.Join(directory, entry.Name), entry.Name)
			if errdefs.IsNotFound(summaryErr) {
				continue
			}
			if summaryErr != nil {
				return nil, summaryErr
			}
			stacks[summary.Name] = *summary
		}
	}
	return stacks, nil
}

func (s *Service) getPersistedStackSourceSummary(ctx context.Context, environmentID, stackName string) (*types.SwarmStackSummary, error) {
	if s.agentMode {
		return nil, errdefs.ErrNotFound
	}
	_, stackSourceDir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, stackName)
	if err != nil {
		return nil, err
	}

	summary, err := s.buildPersistedStackSourceSummary(ctx, stackSourceDir, stackName)
	if errdefs.IsNotFound(err) {
		return nil, errdefs.ErrNotFound
	}
	return summary, err
}

func (s *Service) buildPersistedStackSourceSummary(ctx context.Context, stackSourceDir, stackName string) (*types.SwarmStackSummary, error) {
	composePath, err := stackComposePath(ctx, stackSourceDir, "")
	if err != nil {
		return nil, err
	}
	composeEntry, err := acfs.Root{Path: stackSourceDir}.Stat(ctx, "/"+composePath, acfstypes.StatOptions{FollowFinal: true})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errdefs.ErrNotFound
		}
		return nil, fmt.Errorf("failed to stat swarm stack compose source: %w", err)
	}

	createdAt := composeEntry.ModTime
	updatedAt := composeEntry.ModTime

	envEntry, err := acfs.Root{Path: stackSourceDir}.Stat(ctx, "/"+path.Join(path.Dir(composePath), swarmStackEnvFilename), acfstypes.StatOptions{FollowFinal: true})
	if err == nil {
		if envEntry.ModTime.Before(createdAt) {
			createdAt = envEntry.ModTime
		}
		if envEntry.ModTime.After(updatedAt) {
			updatedAt = envEntry.ModTime
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("failed to stat swarm stack env source: %w", err)
	}

	return &types.SwarmStackSummary{
		ID:        stackName,
		Name:      stackName,
		Namespace: stackName,
		Services:  0,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
		HasSource: true,
	}, nil
}

func (s *Service) RemoveStack(ctx context.Context, environmentID, stackName string) error {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return scopeErr
	}

	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return err
	}

	stackName = strings.TrimSpace(stackName)
	if clusterID, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote {
		if independentServiceSource(ctx) {
			_, err = s.GetStackSource(ctx, environmentID, stackName)
		} else {
			_, err = s.GetStack(ctx, environmentID, stackName)
		}
		if err != nil {
			return err
		}
		if dispatchErr := s.dispatchStackExecution(ctx, environmentID, stackExecution{
			Operation: "remove", ClusterID: clusterID, Source: types.SwarmStackDeployRequest{Name: stackName},
			IndependentService: independentServiceSource(ctx),
		}); dispatchErr != nil {
			return dispatchErr
		}
	} else if runtimeErr := s.removeStackRuntime(ctx, environmentID, stackName, false); runtimeErr != nil {
		return runtimeErr
	}

	return s.deleteStackSource(ctx, environmentID, stackName)
}

func (s *Service) UpStack(ctx context.Context, environmentID, stackName string) error {
	return s.deploySavedStack(ctx, environmentID, stackName, "")
}

func (s *Service) deploySavedStack(ctx context.Context, environmentID, stackName, resolveImage string) error {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return scopeErr
	}
	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return err
	}

	if _, revisionErr := store.deployRevision(); revisionErr != nil {
		return revisionErr
	}

	stackName = strings.TrimSpace(stackName)
	source, err := s.GetStackSource(ctx, environmentID, stackName)
	if err != nil {
		return err
	}

	_, err = deployStackAfterSourceUpdate(s, ctx, environmentID, types.SwarmStackDeployRequest{
		Name:             stackName,
		ComposeContent:   source.ComposeContent,
		ComposePath:      source.ComposePath,
		OverrideContent:  source.OverrideContent,
		EnvContent:       source.EnvContent,
		Files:            source.Files,
		ResolveImage:     resolveImage,
		Prune:            true,
		WithRegistryAuth: true,
	})
	if err == nil && s.kv != nil && !independentServiceSource(ctx) {
		err = s.kv.SetBool(ctx, stackActivationKey(sourceScopeID(ctx, environmentID), stackName), true)
	}
	return err
}

func (s *Service) DownStack(ctx context.Context, environmentID, stackName string) error {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return scopeErr
	}

	nested := ctx.Value(stackSourceLockKey{}) == s
	ctx, unlock := s.lockSource(ctx)
	defer unlock()
	store, err := s.sourceStore(ctx, environmentID)
	if err == nil && !nested {
		err = store.refresh(ctx)
	}
	if err != nil {
		return err
	}

	stackName = strings.TrimSpace(stackName)
	source, err := s.GetStackSource(ctx, environmentID, stackName)
	if errdefs.IsNotFound(err) {
		return common.Classify(common.ErrValidation, fmt.Errorf("swarm stack %s has no saved source to bring it back up", stackName))
	}
	if err != nil {
		return err
	}
	if _, renderErr := s.RenderStackConfig(ctx, environmentID, types.SwarmStackRenderConfigRequest{
		Name:            stackName,
		ComposeContent:  source.ComposeContent,
		OverrideContent: source.OverrideContent,
		EnvContent:      source.EnvContent,
	}); renderErr != nil {
		return common.Classify(common.ErrValidation, fmt.Errorf("swarm stack %s cannot be brought back up from its saved source: %s", stackName, renderErr.Error()))
	}
	if clusterID, remote := ctx.Value(clusterSourceScopeKey{}).(string); remote {
		if dispatchErr := s.dispatchStackExecution(ctx, environmentID, stackExecution{
			Operation: "down", ClusterID: clusterID, Source: types.SwarmStackDeployRequest{Name: stackName},
			IndependentService: independentServiceSource(ctx),
		}); dispatchErr != nil {
			return dispatchErr
		}
	} else if runtimeErr := s.removeStackRuntime(ctx, environmentID, stackName, true); runtimeErr != nil {
		return runtimeErr
	}
	if s.kv != nil && !independentServiceSource(ctx) {
		return s.kv.SetBool(ctx, stackActivationKey(sourceScopeID(ctx, environmentID), stackName), false)
	}
	return nil
}

func (s *Service) removeStackRuntime(ctx context.Context, environmentID, stackName string, requireServices bool) error {
	if err := s.ensureManager(ctx); err != nil {
		return err
	}

	if stackName == "" {
		return errors.New("stack name is required")
	}

	services, err := s.listStackServicesRaw(ctx, stackName)
	if err != nil {
		return err
	}
	switch {
	case len(services) == 0 && requireServices:
		return common.Classify(common.ErrValidation, fmt.Errorf("swarm stack %s is not running", stackName))
	case len(services) == 0:
		if _, persistedErr := s.getPersistedStackSourceSummary(ctx, environmentID, stackName); persistedErr != nil {
			return persistedErr
		}
	default:
		if removeStackServicesErr := s.removeStackServices(ctx, stackName, services); removeStackServicesErr != nil {
			return removeStackServicesErr
		}
	}

	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return fmt.Errorf("failed to connect to Docker: %w", err)
	}

	if removeStackResourcesErr := libswarm.RemoveOwnedResources(ctx, dockerClient, sourceOwnerLabel(ctx), stackName); removeStackResourcesErr != nil {
		return classifySwarmStackError(removeStackResourcesErr, nil)
	}
	return nil
}

func (s *Service) removeStackServices(ctx context.Context, stackName string, services []swarm.Service) error {
	serviceIDs := make(map[string]struct{}, len(services))
	for _, service := range services {
		serviceIDs[service.ID] = struct{}{}
		if _, err := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ServiceRemoveResult, error) {
			return dockerClient.ServiceRemove(ctx, service.ID, client.ServiceRemoveOptions{})
		}); err != nil && !errdefs.IsNotFound(err) {
			return fmt.Errorf("failed to remove swarm service %s: %w", service.Spec.Name, err)
		}
	}

	if err := s.waitForRemovedServiceTasks(ctx, stackName, serviceIDs, 30*time.Second); err != nil {
		return err
	}

	return nil
}

func (s *Service) ListStackServicesPaginated(ctx context.Context, environmentID, stackName string, params pagination.QueryParams) ([]types.SwarmServiceSummary, pagination.Response, error) {
	if err := s.ensureManager(ctx); err != nil {
		return nil, pagination.Response{}, err
	}

	services, err := s.listStackServicesRaw(ctx, stackName)
	if err != nil {
		return nil, pagination.Response{}, err
	}
	if len(services) == 0 {
		if _, err = s.getPersistedStackSourceSummary(ctx, environmentID, stackName); err != nil {
			return nil, pagination.Response{}, err
		}
		return []types.SwarmServiceSummary{}, pagination.BuildResponse(0, 0, params), nil
	}

	return s.paginateServices(ctx, services, params)
}

func (s *Service) ListStackTasksPaginated(ctx context.Context, environmentID, stackName string, params pagination.QueryParams) ([]types.SwarmTaskSummary, pagination.Response, error) {
	if err := s.ensureManager(ctx); err != nil {
		return nil, pagination.Response{}, err
	}

	services, err := s.listStackServicesRaw(ctx, stackName)
	if err != nil {
		return nil, pagination.Response{}, err
	}
	if len(services) == 0 {
		if _, err = s.getPersistedStackSourceSummary(ctx, environmentID, stackName); err != nil {
			return nil, pagination.Response{}, err
		}
		return []types.SwarmTaskSummary{}, pagination.BuildResponse(0, 0, params), nil
	}

	filters := make(client.Filters)
	for _, service := range services {
		filters.Add("service", service.ID)
	}

	return s.listTasks(ctx, filters, params)
}

func (s *Service) RenderStackConfig(ctx context.Context, environmentID string, req types.SwarmStackRenderConfigRequest) (*types.SwarmStackRenderConfigResponse, error) {
	ctx, scopeErr := s.sourceScope(ctx, environmentID)
	if scopeErr != nil {
		return nil, scopeErr
	}

	_, stackSourceDir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, req.Name)
	if err != nil {
		return nil, err
	}
	composePath, err := stackComposePath(ctx, stackSourceDir, req.ComposePath)
	if err != nil {
		return nil, err
	}
	var pm *projects.PathMapper
	if _, remote := ctx.Value(clusterSourceScopeKey{}).(string); !remote {
		if managerErr := s.ensureManager(ctx); managerErr != nil {
			return nil, managerErr
		}
		dockerClient, dockerErr := s.docker.GetClient(ctx)
		if dockerErr != nil {
			return nil, fmt.Errorf("failed to connect to Docker: %w", dockerErr)
		}
		pm = projects.NewPathMapperForConfiguredDirectory(
			ctx,
			s.settingsService.GetStringSetting(ctx, "swarmStackSourcesDirectory"),
			defaultSwarmStackSourceRootDir,
			dockerClient,
		)
	}

	sharedVariables, err := s.sharedStackInputs(ctx)
	if err != nil {
		return nil, err
	}
	result, err := libswarm.RenderStackConfig(ctx, libswarm.StackRenderOptions{
		SharedVariables: sharedVariables,
		Name:            req.Name,
		ComposeContent:  req.ComposeContent,
		OverrideContent: req.OverrideContent,
		EnvContent:      req.EnvContent,
		WorkingDir:      filepath.Join(stackSourceDir, filepath.FromSlash(path.Dir(composePath))),
		BundleRoot:      stackSourceDir,
		PathMapper:      pm,
	})
	if err != nil {
		return nil, classifySwarmStackError(err, sharedVariables)
	}

	var warnings []string
	if result.PreviewWithheld {
		warnings = []string{"Resolved preview and resource names are withheld because shared secret inputs are available. " +
			"Validation used the agent inputs; the original source is unchanged."}
	}
	return &types.SwarmStackRenderConfigResponse{
		PreviewWithheld: result.PreviewWithheld,
		Warnings:        warnings,
		Name:            result.Name,
		RenderedCompose: result.RenderedCompose,
		Services:        result.Services,
		Networks:        result.Networks,
		Volumes:         result.Volumes,
		Configs:         result.Configs,
		Secrets:         result.Secrets,
	}, nil
}

func (s *Service) listStackServicesRaw(ctx context.Context, stackName string) ([]swarm.Service, error) {
	stackName = strings.TrimSpace(stackName)
	if stackName == "" {
		return nil, errors.New("stack name is required")
	}

	stackFilter := make(client.Filters).Add("label", fmt.Sprintf("%s=%s", sourceOwnerLabel(ctx), stackName))
	servicesResult, err := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (client.ServiceListResult, error) {
		return dockerClient.ServiceList(ctx, client.ServiceListOptions{
			Filters: stackFilter,
			Status:  true,
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list stack services: %w", err)
	}

	return servicesResult.Items, nil
}

func (s *Service) waitForRemovedServiceTasks(ctx context.Context, stackName string, serviceIDs map[string]struct{}, timeout time.Duration) error {
	if len(serviceIDs) == 0 {
		return nil
	}

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	// Docker rejects a service filter naming a removed service, so filter by stack label.
	taskFilters := make(client.Filters).Add("label", fmt.Sprintf("%s=%s", sourceOwnerLabel(ctx), stackName))

	for {
		tasksResult, err := s.docker.Call(waitCtx, func(ctx context.Context, dockerClient *client.Client) (client.TaskListResult, error) {
			return dockerClient.TaskList(ctx, client.TaskListOptions{Filters: taskFilters})
		})
		if err != nil {
			return fmt.Errorf("failed to list tasks while waiting for stack removal: %w", err)
		}

		hasActiveTasks := slices.ContainsFunc(tasksResult.Items, func(task swarm.Task) bool {
			if _, removed := serviceIDs[task.ServiceID]; !removed {
				return false
			}
			return !slices.Contains([]swarm.TaskState{
				swarm.TaskStateComplete,
				swarm.TaskStateShutdown,
				swarm.TaskStateFailed,
				swarm.TaskStateRejected,
				swarm.TaskStateRemove,
				swarm.TaskStateOrphaned,
			}, task.Status.State)
		})
		if !hasActiveTasks {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return fmt.Errorf("timed out waiting for stack task convergence: %w", waitCtx.Err())
		case <-ticker.C:
		}
	}
}

func (s *Service) upsertStackSource(ctx context.Context, environmentID, stackName string, source *types.SwarmStackSource) error {
	var keyErr error
	ctx, keyErr = s.clusterSOPS(ctx)
	if keyErr != nil {
		return keyErr
	}
	stackName = strings.TrimSpace(stackName)
	if stackName == "" {
		return errors.New("stack name is required")
	}

	rootDir, stackSourceDir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, stackName)
	if err != nil {
		return err
	}

	previous, err := s.GetStackSource(ctx, environmentID, stackName)
	if err != nil && !errors.Is(err, errdefs.ErrNotFound) {
		return err
	}
	if bindingErr := s.checkInputBindings(ctx, environmentID, stackName, previous, source.Files); bindingErr != nil {
		return bindingErr
	}

	syncFiles, err := s.stackSourceFiles(ctx, source, stackSourceDir)
	if err != nil {
		return err
	}

	stackLogical, err := acfs.Root{Path: rootDir}.LogicalPath(stackSourceDir)
	if err != nil {
		return fmt.Errorf("swarm stack source directory is outside its root: %w", err)
	}
	if mkdirAllErr := (acfs.Host{}).MkdirAll(ctx, rootDir, kitfs.DirPerm); mkdirAllErr != nil {
		return fmt.Errorf("failed to create swarm stack source root: %w", mkdirAllErr)
	}
	if mkdirAllErr := (acfs.Root{Path: rootDir}).MkdirAll(ctx, stackLogical, kitfs.DirPerm); mkdirAllErr != nil {
		return fmt.Errorf("failed to create swarm stack source directory: %w", mkdirAllErr)
	}

	existingFiles := make([]string, 0)
	if _, walkErr := (acfs.Root{Path: stackSourceDir}).Walk(
		ctx,
		"/",
		acfstypes.WalkOptions{},
		func(entry acfstypes.Entry) error {
			if entry.IsDirectory || entry.IsSymlink {
				return nil
			}
			existingFiles = append(existingFiles, strings.TrimPrefix(entry.Path, "/"))
			return nil
		},
	); walkErr != nil {
		return fmt.Errorf("failed to inspect existing swarm stack files: %w", walkErr)
	}

	writtenFiles, err := projects.WriteSyncedDirectory(ctx, rootDir, stackSourceDir, syncFiles)
	if err != nil {
		return fmt.Errorf("failed to write swarm stack files: %w", err)
	}
	if cleanupRemovedFilesErr := projects.CleanupRemovedFiles(ctx, rootDir, stackSourceDir, existingFiles, writtenFiles); cleanupRemovedFilesErr != nil {
		return fmt.Errorf("failed to remove stale swarm stack files: %w", cleanupRemovedFilesErr)
	}

	store, err := s.sourceStore(ctx, environmentID)
	if err != nil {
		return err
	}
	return store.save(ctx, stackSourceDir, syncFiles)
}

func stackComposePath(ctx context.Context, root, requested string) (string, error) {
	switch requested {
	case swarmStackComposeFilename, types.SwarmCDComposePath:
		return requested, nil
	case "":
		stack := acfs.Root{Path: root}
		for _, candidate := range []string{swarmStackComposeFilename, types.SwarmCDComposePath} {
			_, err := stack.Stat(ctx, "/"+candidate, acfstypes.StatOptions{})
			if err == nil {
				return candidate, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("failed to inspect stack bundle layout: %w", err)
			}
		}
		return swarmStackComposeFilename, nil
	default:
		return "", common.Classify(common.ErrBadRequest, fmt.Errorf("unsupported stack Compose path %q", requested))
	}
}

func (s *Service) stackSourceFiles(ctx context.Context, source *types.SwarmStackSource, existingDirectory string) ([]projects.SyncFile, error) {
	for _, contents := range []string{source.ComposeContent, source.OverrideContent} {
		var root map[string]yaml.Node
		if err := yaml.Unmarshal([]byte(contents), &root); err == nil {
			if _, hasName := root["name"]; hasName {
				return nil, common.Classify(common.ErrBadRequest, errors.New("remove top-level name from Swarm Compose and use the stack name instead"))
			}
		}
	}
	overridePath := path.Join(path.Dir(source.ComposePath), swarmStackOverrideFilename)
	envPath := path.Join(path.Dir(source.ComposePath), swarmStackEnvFilename)
	syncFiles := make([]projects.SyncFile, 0, len(source.Files)+3)
	syncFiles = append(syncFiles, projects.SyncFile{
		RelativePath: source.ComposePath,
		Content:      []byte(source.ComposeContent),
	})
	if source.OverrideContent != "" {
		syncFiles = append(syncFiles, projects.SyncFile{
			RelativePath: overridePath,
			Content:      []byte(source.OverrideContent),
		})
	}
	if source.EnvContent != "" {
		syncFiles = append(syncFiles, projects.SyncFile{
			RelativePath: envPath,
			Content:      []byte(source.EnvContent),
		})
	}

	recipients := s.sopsRecipients(ctx)
	source.Files = slices.Clone(source.Files)
	for i, file := range source.Files {
		relativePath := filepath.ToSlash(filepath.Clean(file.RelativePath))
		if relativePath == "." {
			return nil, errors.New("swarm stack file path is required")
		}
		if relativePath == source.ComposePath || relativePath == overridePath || relativePath == envPath {
			continue
		}
		if source.ComposePath == types.SwarmCDComposePath && relativePath == swarmStackComposeFilename {
			return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("stack bundle contains a second Compose entry point: %s", relativePath))
		}
		if !filepath.IsLocal(file.RelativePath) {
			return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("invalid stack bundle file path: %s", file.RelativePath))
		}
		protect := strings.HasPrefix(relativePath, "secrets/")
		if existingDirectory != "" && strings.HasPrefix(relativePath, "files/") {
			oldContent, readErr := (acfs.Root{Path: existingDirectory}).ReadFile(ctx, "/"+relativePath)
			if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
				return nil, fmt.Errorf("failed to check existing config protection: %w", readErr)
			}
			protect = libswarm.IsEncryptedSourceFile(oldContent, relativePath)
		}
		if protect {
			encrypted, err := libswarm.EncryptSourceSecret(file.Content, relativePath, recipients)
			if err != nil {
				return nil, common.Classify(common.ErrBadRequest, fmt.Errorf("could not protect %s: %w", relativePath, err))
			}
			file.Content = encrypted
			file.NeedsSOPSKey = stackSecretNeedsKey(ctx, relativePath, encrypted)
			source.Files[i] = file
		}
		syncFiles = append(syncFiles, projects.SyncFile{RelativePath: relativePath, Content: file.Content})
	}
	return syncFiles, nil
}

// reservedFileContent returns content, or when it is empty the workspace file saved under the reserved name,
// so a file created as ".env" or "compose.override.yaml" is applied instead of silently dropped.
func reservedFileContent(content, filename string, files []types.SwarmSyncFile) string {
	index := slices.IndexFunc(files, func(file types.SwarmSyncFile) bool {
		return filepath.ToSlash(filepath.Clean(file.RelativePath)) == filename
	})
	if content != "" || index < 0 {
		return content
	}
	return string(files[index].Content)
}

func (s *Service) deleteStackSource(ctx context.Context, environmentID, stackName string) error {
	if strings.TrimSpace(stackName) == "" {
		return errors.New("stack name is required")
	}

	rootDir, stackSourceDir, err := s.resolveSwarmStackSourceDir(ctx, environmentID, stackName)
	if err != nil {
		return err
	}

	stackLogical, err := acfs.Root{Path: rootDir}.LogicalPath(stackSourceDir)
	if err != nil {
		return fmt.Errorf("swarm stack source directory is outside its root: %w", err)
	}
	if removeAllErr := (acfs.Root{Path: rootDir}).RemoveAll(ctx, stackLogical); removeAllErr != nil {
		return fmt.Errorf("failed to remove swarm stack source directory: %w", removeAllErr)
	}

	environmentDir := filepath.Dir(stackSourceDir)
	if environmentDir != rootDir {
		if removeErr := (acfs.Root{Path: rootDir}).Remove(ctx, path.Dir(stackLogical)); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			slog.DebugContext(ctx, "swarm stack source environment directory cleanup skipped", "dir", environmentDir, "error", removeErr)
		}
	}

	store, err := s.sourceStore(ctx, environmentID)
	if err != nil {
		return err
	}
	if saveErr := store.save(ctx, stackSourceDir, nil); saveErr != nil {
		return saveErr
	}
	if s.db != nil {
		if deleteErr := stackBindings(s.db.WithContext(ctx), sourceScopeID(ctx, environmentID), stackName, independentServiceSource(ctx)).Delete(&stackInputBinding{}).Error; deleteErr != nil {
			return deleteErr
		}
	}

	if s.kv != nil && !independentServiceSource(ctx) {
		scope := sourceScopeID(ctx, environmentID)
		key := stackDeploymentKey(scope, stackName)
		s.scheduler.RemoveJob(ctx, key)
		resultKey := stackResultPrefix + projects.SanitizeProjectName(scope) + ":" + projects.SanitizeProjectName(stackName)
		return errors.Join(s.kv.Delete(ctx, key), s.kv.Delete(ctx, stackActivationKey(sourceScopeID(ctx, environmentID), stackName)), s.kv.Delete(ctx, resultKey))
	}
	return nil
}

func (s *Service) resolveSwarmStackSourceDir(ctx context.Context, environmentID, stackName string) (string, string, error) {
	name := projects.SanitizeProjectName(strings.TrimSpace(stackName))
	if name == "" || strings.Trim(name, "_") == "" {
		return "", "", errors.New("invalid stack name")
	}

	root, directories := s.stackSourceDirectories(ctx, environmentID)
	for _, directory := range directories {
		candidate := filepath.Join(directory, name)
		logical, err := (acfs.Root{Path: root}).LogicalPath(candidate)
		if err != nil {
			return "", "", err
		}
		exists, err := (acfs.Root{Path: root}).Exists(ctx, logical)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", "", err
		}
		if exists {
			return root, candidate, nil
		}
	}
	return root, filepath.Join(directories[0], name), nil
}

func (s *Service) stackSourceDirectories(ctx context.Context, environmentID string) (string, [2]string) {
	target := projects.SanitizeProjectName(cmp.Or(strings.TrimSpace(sourceScopeID(ctx, environmentID)), "0"))
	if strings.Trim(target, "_") == "" {
		target = "0"
	}

	root := projects.ResolveConfiguredContainerDirectory(ctx, s.settingsService.GetStringSetting(ctx, "swarmStackSourcesDirectory"), defaultSwarmStackSourceRootDir)
	folder := "stacks"
	if independentServiceSource(ctx) {
		folder = "services"
	}
	directory := filepath.Join(root, folder)
	if target != "0" {
		directory = filepath.Join(root, "targets", target, folder)
	}
	if independentServiceSource(ctx) {
		return root, [2]string{directory, directory}
	}
	return root, [2]string{directory, filepath.Join(root, target)}
}

func (s *Service) sharedStackInputs(ctx context.Context) ([]types.EnvVariable, error) {
	directory, err := projects.GetProjectsDirectory(ctx, s.settingsService.GetStringSetting(ctx, "projectsDirectory"))
	if err != nil {
		return nil, common.Classify(common.ErrUnavailable, errors.New("shared variables on this agent could not be read; check the projects directory permissions"))
	}
	summary, err := projects.ReadSharedEnvironment(ctx, directory)
	return summary.Variables, err
}

func classifySwarmStackError(err error, sharedVariables []types.EnvVariable) error {
	if errors.Is(err, libswarm.ErrInvalidStack) {
		err = common.Classify(common.ErrBadRequest, err)
	}
	if slices.ContainsFunc(sharedVariables, func(variable types.EnvVariable) bool { return variable.IsSecret }) {
		apiErr := common.ToAPIError(common.ClassifyDockerError(err))
		message := cmp.Or(libswarm.StackValidationHint(err), "Stack operation failed with shared secret inputs; check the original source and selected agent")
		return common.NewAPIError(message, apiErr.Code, apiErr.HTTPStatus())
	}
	return err
}
