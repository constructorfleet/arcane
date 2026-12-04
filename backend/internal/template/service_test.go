package template

import (
	"context"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libtnb/sqlite"
	"github.com/samber/mo"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"kit.getarcane.app/cache"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

func setupTemplateServiceTestDB(t *testing.T) *database.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&TemplateRegistry{}, &ComposeTemplate{}))

	return &database.DB{DB: db}
}

func setTestWorkingDir(t *testing.T, dir string) {
	t.Helper()

	originalDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))

	t.Cleanup(func() {
		require.NoError(t, os.Chdir(originalDir))
	})
}

func makePublicTestClient(t *testing.T, server *httptest.Server) (*http.Client, httpx.LookupIPFunc, string) {
	t.Helper()

	parsedURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	listenerAddr := server.Listener.Addr().String()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dialer := &net.Dialer{}
		return dialer.DialContext(ctx, network, listenerAddr)
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
	}

	lookupIP := func(ctx context.Context, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}

	baseURL := "http://templates.example.test:" + parsedURL.Port()
	return client, lookupIP, baseURL
}

func TestFetchRegistryTemplates_ReusesCachedIconsOnNotModified(t *testing.T) {
	var composeHits atomic.Int32
	var composeURL string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			if r.Header.Get("If-Modified-Since") != "" {
				w.WriteHeader(http.StatusNotModified)
				return
			}

			w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
			_, _ = w.Write([]byte(`{
  "name": "Demo Registry",
  "description": "Registry used in tests",
  "version": "1.0.0",
  "author": "Arcane",
  "templates": [
    {
      "id": "good",
      "name": "Good Template",
      "description": "Has a registry icon",
      "version": "1.0.0",
      "author": "Arcane",
      "compose_url": "` + composeURL + `",
      "env_url": "",
      "documentation_url": "",
      "icon_url": "https://cdn.example/good.png",
      "tags": ["demo"]
    },
    {
      "id": "plain",
      "name": "Plain Template",
      "description": "Only has a compose icon",
      "version": "1.0.0",
      "author": "Arcane",
      "compose_url": "` + composeURL + `",
      "env_url": "",
      "documentation_url": "",
      "tags": ["demo"]
    }
  ]
}`))
		case "/compose.yml":
			composeHits.Add(1)
			_, _ = w.Write([]byte(`x-arcane:
  icon: https://cdn.example/compose.png
services:
  app:
    image: nginx:alpine
`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, lookupIP, baseURL := makePublicTestClient(t, server)
	registryURL := baseURL + "/registry.json"
	composeURL = baseURL + "/compose.yml"

	service := &TemplateService{
		httpClient:        client,
		lookupIP:          lookupIP,
		registryFetchMeta: make(map[string]*registryFetchMeta),
	}
	registry := &TemplateRegistry{
		ID:      "reg-1",
		Name:    "Demo Registry",
		URL:     registryURL,
		Enabled: true,
	}

	templates, err := service.fetchRegistryTemplates(t.Context(), registry, service.remoteGeneration.Load())
	require.NoError(t, err)
	require.Len(t, templates, 2)
	require.NotNil(t, templates[0].Metadata)
	require.NotNil(t, templates[0].Metadata.IconURL)
	require.Equal(t, "https://cdn.example/good.png", *templates[0].Metadata.IconURL)
	require.Nil(t, templates[1].Metadata.IconURL)

	cachedTemplates, err := service.fetchRegistryTemplates(t.Context(), registry, service.remoteGeneration.Load())
	require.NoError(t, err)
	require.Len(t, cachedTemplates, 2)
	require.NotNil(t, cachedTemplates[0].Metadata)
	require.NotNil(t, cachedTemplates[0].Metadata.IconURL)
	require.Equal(t, "https://cdn.example/good.png", *cachedTemplates[0].Metadata.IconURL)
	require.Zero(t, composeHits.Load())
}

func TestDownloadTemplate_PreservesIconURL(t *testing.T) {
	tempDir := t.TempDir()
	setTestWorkingDir(t, tempDir)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/compose.yaml":
			_, _ = w.Write([]byte(`services:
  app:
    image: nginx:alpine
`))
		case "/template.env":
			_, _ = w.Write([]byte("APP_PORT=8080\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, lookupIP, baseURL := makePublicTestClient(t, server)

	settingsSvc := minimalSettingsServiceForTest(t)
	require.NoError(t, settingsSvc.UpdateSetting(t.Context(), "templatesDirectory", filepath.Join(tempDir, "templates")))

	service := &TemplateService{
		db:                setupTemplateServiceTestDB(t),
		httpClient:        client,
		lookupIP:          lookupIP,
		settingsService:   settingsSvc,
		registryFetchMeta: make(map[string]*registryFetchMeta),
	}

	remoteTemplate := &ComposeTemplate{
		ID:          "remote:reg-1:demo",
		Name:        "Demo Template",
		Description: "Remote template",
		IsRemote:    true,
		IsCustom:    false,
		RegistryID:  mo.EmptyableToOption(strings.TrimSpace("reg-1")).ToPointer(),
		Metadata: &ComposeTemplateMetadata{
			RemoteURL:       mo.EmptyableToOption(strings.TrimSpace(baseURL + "/compose.yaml")).ToPointer(),
			EnvURL:          mo.EmptyableToOption(strings.TrimSpace(baseURL + "/template.env")).ToPointer(),
			IconURL:         mo.EmptyableToOption(strings.TrimSpace("https://cdn.example/download.png")).ToPointer(),
			RegistryIconURL: mo.EmptyableToOption(strings.TrimSpace("https://cdn.example/download.png")).ToPointer(),
		},
	}

	downloaded, err := service.DownloadTemplate(t.Context(), remoteTemplate)
	require.NoError(t, err)
	require.NotNil(t, downloaded)
	require.False(t, downloaded.IsRemote)
	require.NotNil(t, downloaded.Metadata)
	require.NotNil(t, downloaded.Metadata.IconURL)
	require.Equal(t, "https://cdn.example/download.png", *downloaded.Metadata.IconURL)

	var stored ComposeTemplate
	require.NoError(t, service.db.WithContext(t.Context()).First(&stored, "id = ?", downloaded.ID).Error)
	require.NotNil(t, stored.Metadata)
	require.NotNil(t, stored.Metadata.IconURL)
	require.Equal(t, "https://cdn.example/download.png", *stored.Metadata.IconURL)

	// Filesystem sync and parsed content must not clear the registry icon.
	content, err := service.GetTemplateContentWithParsedData(t.Context(), downloaded.ID)
	require.NoError(t, err)
	require.NotNil(t, content.Template.Metadata)
	require.NotNil(t, content.Template.Metadata.IconURL)
	require.Equal(t, "https://cdn.example/download.png", *content.Template.Metadata.IconURL)

	// A compose icon wins, and removing it restores the registry icon.
	for _, tc := range []struct{ compose, icon string }{
		{"x-arcane:\n  icon: https://cdn.example/compose.png\nservices:\n  app:\n    image: nginx:alpine\n", "https://cdn.example/compose.png"},
		{"services:\n  app:\n    image: nginx:alpine\n", "https://cdn.example/download.png"},
	} {
		require.NoError(t, service.UpdateTemplate(t.Context(), downloaded.ID, types.Template{Content: tc.compose}, map[string]bool{"content": true, "envContent": true}))
		require.NoError(t, service.db.WithContext(t.Context()).First(&stored, "id = ?", downloaded.ID).Error)
		require.NotNil(t, stored.Metadata)
		require.NotNil(t, stored.Metadata.IconURL)
		require.Equal(t, tc.icon, *stored.Metadata.IconURL)
	}
}

func TestDownloadTemplate_DoesNotOverwriteUnownedTemplate(t *testing.T) {
	tempDir := t.TempDir()
	setTestWorkingDir(t, tempDir)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compose.yaml" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("services:\n  app:\n    image: nginx:alpine\n"))
	}))
	defer server.Close()

	client, lookupIP, baseURL := makePublicTestClient(t, server)

	templatesDir := filepath.Join(tempDir, "templates")
	settingsSvc := minimalSettingsServiceForTest(t)
	require.NoError(t, settingsSvc.UpdateSetting(t.Context(), "templatesDirectory", templatesDir))

	service := &TemplateService{
		db:                setupTemplateServiceTestDB(t),
		httpClient:        client,
		lookupIP:          lookupIP,
		settingsService:   settingsSvc,
		registryFetchMeta: make(map[string]*registryFetchMeta),
	}

	customCompose := "services:\n  custom:\n    image: busybox\n"
	customComposePath := filepath.Join(templatesDir, "nginx", "compose.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(customComposePath), 0o755))
	require.NoError(t, os.WriteFile(customComposePath, []byte(customCompose), 0o600))
	custom := &ComposeTemplate{
		ID:          "custom-nginx",
		Name:        "nginx",
		Description: "Imported from " + customComposePath,
		Content:     customCompose,
		IsCustom:    true,
	}
	require.NoError(t, service.db.WithContext(t.Context()).Create(custom).Error)

	remoteTemplate := &ComposeTemplate{
		ID:       "remote:reg-1:nginx",
		Name:     "nginx",
		IsRemote: true,
		Metadata: &ComposeTemplateMetadata{
			RemoteURL: new(baseURL + "/compose.yaml"),
		},
	}

	downloaded, err := service.DownloadTemplate(t.Context(), remoteTemplate)
	require.NoError(t, err)
	require.NotEqual(t, custom.ID, downloaded.ID)
	require.Equal(t, "nginx-2", downloaded.Name)

	onDisk, err := os.ReadFile(customComposePath)
	require.NoError(t, err)
	require.Equal(t, customCompose, string(onDisk))

	var stored ComposeTemplate
	require.NoError(t, service.db.WithContext(t.Context()).First(&stored, "id = ?", custom.ID).Error)
	require.Equal(t, customCompose, stored.Content)

	redownloaded, err := service.DownloadTemplate(t.Context(), remoteTemplate)
	require.NoError(t, err)
	require.Equal(t, downloaded.ID, redownloaded.ID)

	movedDir := filepath.Join(templatesDir, "nginx-3")
	require.NoError(t, os.Rename(filepath.Join(templatesDir, "nginx-2"), movedDir))
	require.NoError(t, service.db.WithContext(t.Context()).Model(&ComposeTemplate{}).Where("id = ?", downloaded.ID).Updates(map[string]any{
		"name":        "nginx-3",
		"description": "Imported from " + filepath.Join(movedDir, "compose.yaml"),
	}).Error)

	movedDownload, err := service.DownloadTemplate(t.Context(), remoteTemplate)
	require.NoError(t, err)
	require.Equal(t, downloaded.ID, movedDownload.ID)
	require.Equal(t, "nginx-3", movedDownload.Name)
	require.NoDirExists(t, filepath.Join(templatesDir, "nginx-2"))
	require.FileExists(t, filepath.Join(movedDir, "compose.yaml"))
}

func TestGetAllTemplatesPaginated_FiltersByType(t *testing.T) {
	tempDir := t.TempDir()
	setTestWorkingDir(t, tempDir)

	now := time.Now()
	db := setupTemplateServiceTestDB(t)
	localTemplates := []ComposeTemplate{
		{
			ID: "local-one", Kind: "stack", CreatedAt: now, UpdatedAt: &now,
			Metadata:    &ComposeTemplateMetadata{IconURL: new("nginx"), Tags: []string{"infra"}, Author: new("operator")},
			Name:        "Local One",
			Description: "Local template",
			Content:     "services: {}",
			IsCustom:    true,
			IsRemote:    false,
		},
		{
			ID: "local-two", Kind: "service", CreatedAt: now, UpdatedAt: &now,
			Metadata:    &ComposeTemplateMetadata{IconURL: new("https://cdn.example/local.png")},
			Name:        "Local Two",
			Description: "Local template",
			Content:     "services: {}",
			IsCustom:    true,
			IsRemote:    false,
		},
		{
			ID: "local-variants", CreatedAt: now, UpdatedAt: &now,
			Name: "Local variants", IsCustom: true,
			Content:    "x-arcane:\n  icon-light: nginx\n  icon-dark: ${DARK_ICON}\nservices: {}\n",
			EnvContent: new("DARK_ICON=https://cdn.example/dark.png\n"),
		},
	}
	require.NoError(t, db.WithContext(t.Context()).Create(&localTemplates).Error)

	service := NewTemplateService(t.Context(), db, http.DefaultClient, minimalSettingsServiceForTest(t))
	service.remoteCache.Set(cache.Entry[uint64, []ComposeTemplate]{
		Key: service.remoteGeneration.Load(),
		Value: []ComposeTemplate{
			{
				ID: "remote-one", CreatedAt: now, UpdatedAt: &now,
				Metadata:    &ComposeTemplateMetadata{IconURL: new("redis")},
				Name:        "Remote One",
				Description: "Remote template",
				Content:     "services: {}",
				IsRemote:    true,
				RegistryID:  mo.EmptyableToOption(strings.TrimSpace("registry-one")).ToPointer(),
			},
		},
	})

	tests := []struct {
		name           string
		typeFilter     string
		kindFilter     string
		registryFilter string
		tagFilter      string
		authorFilter   string
		catalog        string
		wantIDs        []string
	}{
		{name: "local", typeFilter: "false", wantIDs: []string{"local-one", "local-two", "local-variants"}},
		{name: "remote", typeFilter: "true", wantIDs: []string{"remote-one"}},
		{name: "registry independently", registryFilter: "registry-one", wantIDs: []string{"remote-one"}},
		{name: "tag", tagFilter: "infra", wantIDs: []string{"local-one"}},
		{name: "author", authorFilter: "operator", wantIDs: []string{"local-one"}},
		{name: "registry plus local type", registryFilter: "registry-one", typeFilter: "false", wantIDs: []string{}},
		{name: "stack", kindFilter: "stack", wantIDs: []string{"local-one"}},
		{name: "service", kindFilter: "service", wantIDs: []string{"local-two"}},
		{name: "compose includes remote and legacy", kindFilter: "compose", wantIDs: []string{"local-variants", "remote-one"}},
		{name: "remote and stack filters remain independent", typeFilter: "true", kindFilter: "stack", wantIDs: []string{}},
		{name: "both", typeFilter: "false,true", wantIDs: []string{"local-one", "local-two", "local-variants", "remote-one"}},
		{name: "preferred catalog", typeFilter: "false,true", catalog: "dashboard-icons", wantIDs: []string{"local-one", "local-two", "local-variants", "remote-one"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if tt.catalog != "" {
				ctx = context.WithValue(ctx, types.CurrentUserContextKey{}, &types.Actor{
					Preferences: types.UserPreferences{IconCatalog: new(tt.catalog)},
				})
			}
			filters := map[string]string{
				"type":     tt.typeFilter,
				"kind":     tt.kindFilter,
				"registry": tt.registryFilter,
				"tags":     tt.tagFilter,
				"author":   tt.authorFilter,
			}
			maps.DeleteFunc(filters, func(_, value string) bool { return value == "" })

			templates, _, err := service.GetAllTemplatesPaginated(ctx, pagination.QueryParams{
				Start: 0, Limit: 20,
				Filters: filters,
			})
			require.NoError(t, err)
			require.ElementsMatch(t, tt.wantIDs, templateIDs(templates))
			for _, template := range templates {
				if !template.IsRemote {
					require.Empty(t, template.Content)
					require.Nil(t, template.EnvContent)
				}
				require.NotNil(t, template.Metadata)
				require.NotNil(t, template.Metadata.IconURL)
				if template.ID == "local-variants" {
					wantLight := "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/nginx-light.svg"
					if tt.catalog == "dashboard-icons" {
						wantLight = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/nginx.svg"
					}
					require.Equal(t, wantLight, *template.Metadata.IconLightURL)
					require.Equal(t, "https://cdn.example/dark.png", *template.Metadata.IconDarkURL)
					continue
				}
				require.Equal(t, template.Metadata.IconURL, template.Metadata.IconLightURL)
				require.Equal(t, template.Metadata.IconURL, template.Metadata.IconDarkURL)
				if template.ID == "local-two" {
					require.Equal(t, "https://cdn.example/local.png", *template.Metadata.IconURL)
					continue
				}
				slug := "nginx"
				if template.IsRemote {
					slug = "redis"
				}
				prefix := "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/"
				if tt.catalog == "dashboard-icons" {
					prefix = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/"
				}
				require.Equal(t, prefix+slug+".svg", *template.Metadata.IconURL)
			}
		})
	}
	var stored ComposeTemplate
	require.NoError(t, db.First(&stored, "id = ?", "local-one").Error)
	require.Equal(t, "nginx", *stored.Metadata.IconURL)
	cached, found, err := service.remoteCache.Get(service.remoteGeneration.Load())
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "redis", *cached[0].Metadata.IconURL)
}

func templateIDs(templates []types.Template) []string {
	ids := make([]string, 0, len(templates))
	for _, template := range templates {
		ids = append(ids, template.ID)
	}
	return ids
}

func TestFetchRaw_BlocksUnsafeRemoteURL(t *testing.T) {
	service := &TemplateService{
		httpClient:        http.DefaultClient,
		registryFetchMeta: make(map[string]*registryFetchMeta),
	}

	_, err := service.FetchRaw(t.Context(), "http://127.0.0.1:8080/registry.json")
	require.Error(t, err)
	require.ErrorIs(t, err, common.ErrUnsafeRemoteURL)
}

func TestSyncLocalTemplatesFromFilesystem_PopulatesIconURL(t *testing.T) {
	tempDir := t.TempDir()

	templatesRoot := filepath.Join(tempDir, "templates")
	templateDir := filepath.Join(templatesRoot, "example")
	require.NoError(t, os.MkdirAll(templateDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(templateDir, "compose.yaml"), []byte(`x-arcane:
  icon: https://cdn.example/local.png
services:
  app:
    image: nginx:alpine
`), 0o644))

	settingsSvc := minimalSettingsServiceForTest(t)
	require.NoError(t, settingsSvc.UpdateSetting(t.Context(), "templatesDirectory", templatesRoot))

	service := &TemplateService{
		db:                setupTemplateServiceTestDB(t),
		httpClient:        http.DefaultClient,
		settingsService:   settingsSvc,
		registryFetchMeta: make(map[string]*registryFetchMeta),
	}

	require.NoError(t, service.SyncLocalTemplatesFromFilesystem(t.Context()))

	var stored ComposeTemplate
	require.NoError(t, service.db.WithContext(t.Context()).First(&stored, "name = ?", "example").Error)
	require.NotNil(t, stored.Metadata)
	require.NotNil(t, stored.Metadata.IconURL)
	require.Equal(t, "https://cdn.example/local.png", *stored.Metadata.IconURL)
	compose := "\n# authored source\n" + stored.Content + "\n\n"
	env := "\n \t \n"
	require.NoError(t, service.UpdateTemplate(t.Context(), stored.ID, types.Template{
		Content: compose, EnvContent: new(env),
	}, map[string]bool{"content": true, "envContent": true}))
	composeBytes, err := os.ReadFile(filepath.Join(templateDir, "compose.yaml"))
	require.NoError(t, err)
	require.Equal(t, compose, string(composeBytes))
	envBytes, err := os.ReadFile(filepath.Join(templateDir, ".env.example"))
	require.NoError(t, err)
	require.Equal(t, env, string(envBytes))
	require.NoError(t, service.SyncLocalTemplatesFromFilesystem(t.Context()))
	var refreshed ComposeTemplate
	require.NoError(t, service.db.WithContext(t.Context()).First(&refreshed, "id = ?", stored.ID).Error)
	require.Equal(t, compose, refreshed.Content)
	require.NotNil(t, refreshed.EnvContent)
	require.Equal(t, env, *refreshed.EnvContent)
}

func TestGetTemplate_ForceRefreshesRemoteCacheOnMiss(t *testing.T) {
	tempDir := t.TempDir()
	setTestWorkingDir(t, tempDir)

	var registryHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/registry.json" {
			http.NotFound(w, r)
			return
		}
		registryHits.Add(1)
		_, _ = w.Write([]byte(`{
  "name": "Demo Registry",
  "description": "Test",
  "version": "1.0.0",
  "author": "Arcane",
  "templates": [
    {
      "id": "affine",
      "name": "AFFiNE",
      "description": "",
      "version": "1.0.0",
      "author": "Arcane",
      "compose_url": "",
      "env_url": "",
      "documentation_url": "",
      "tags": []
    }
  ]
}`))
	}))
	defer server.Close()

	client, lookupIP, baseURL := makePublicTestClient(t, server)
	db := setupTemplateServiceTestDB(t)

	registry := &TemplateRegistry{
		ID:      "reg-1",
		Name:    "Demo",
		URL:     baseURL + "/registry.json",
		Enabled: true,
	}
	require.NoError(t, db.WithContext(t.Context()).Create(registry).Error)

	settingsSvc := minimalSettingsServiceForTest(t)
	// Point templates+projects directories at tempDir so sync calls don't try to
	// touch the real /app filesystem during tests.
	require.NoError(t, settingsSvc.UpdateSetting(t.Context(), "templatesDirectory", filepath.Join(tempDir, "templates")))
	require.NoError(t, settingsSvc.UpdateSetting(t.Context(), "projectsDirectory", filepath.Join(tempDir, "projects")))

	service := NewTemplateService(t.Context(), db, client, settingsSvc)
	service.lookupIP = lookupIP

	got, err := service.GetTemplate(t.Context(), "remote:reg-1:affine")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.True(t, got.IsRemote)
	require.Equal(t, "AFFiNE", got.Name)
	require.GreaterOrEqual(t, registryHits.Load(), int32(1), "registry should be fetched at least once")

	_, err = service.GetTemplate(t.Context(), "remote:reg-1:does-not-exist")
	require.Error(t, err)
	require.Contains(t, err.Error(), "not found")
}

func minimalSettingsServiceForTest(t *testing.T) *settings.SettingsService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&settings.SettingVariable{}))
	svc, err := newSettingsServiceForTest(t, t.Context(), &database.DB{DB: db})
	require.NoError(t, err)
	return svc
}

func newSettingsServiceForTest(t testing.TB, ctx context.Context, db *database.DB) (*settings.SettingsService, error) {
	t.Helper()
	svc, err := settings.NewSettingsService(settings.SettingsServiceParams{
		Ctx:    ctx,
		DB:     db,
		Config: &config.Config{},
		Env:    settings.Env{},
	})
	if err == nil {
		t.Cleanup(func() { require.NoError(t, svc.Stop(context.WithoutCancel(t.Context()))) })
	}
	return svc, err
}
