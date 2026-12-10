package stacks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/types/v3"
)

func TestObservedComposeAdoptsOwnedUnsharedConfigs(t *testing.T) {
	const ownedService = `{"ID":"web","Spec":{"Name":"demo_web","Labels":{"com.docker.stack.namespace":"demo"},
	"TaskTemplate":{"Networks":[{"Target":"overlay-1","Aliases":["web","api"]},{"Target":"overlay-2","Aliases":["metrics"]}],"ContainerSpec":{"Image":"busybox","Configs":[
	{"ConfigID":"one","ConfigName":"owned","File":{"Name":"/etc/owned","UID":"42","GID":"7","Mode":288}},
	{"ConfigID":"two","ConfigName":"shared","File":{"Name":"/etc/shared","Mode":292}},
	{"ConfigID":"three","ConfigName":"foreign","File":{"Name":"/etc/foreign","Mode":292}}]}}}}`
	const foreignService = `{"ID":"outside","Spec":{"Name":"other_web","Labels":{"com.docker.stack.namespace":"other"},
	"TaskTemplate":{"ContainerSpec":{"Configs":[{"ConfigID":"two","ConfigName":"shared","File":{"Name":"/etc/shared"}}]}}}}`

	db := setupSwarmServiceTestDB(t)
	settings, err := newSettingsServiceForSwarmTest(t, t.Context(), db)
	require.NoError(t, err)
	networkInventory := `[{"Id":"overlay-1","Name":"traefik-public"},{"Id":"overlay-2","Name":"demo_default"}]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Errorf("unexpected Docker mutation: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/v1.41") {
		case "/services":
			if r.URL.Query().Get("filters") != "" {
				_, _ = w.Write([]byte("[" + ownedService + "]"))
			} else {
				_, _ = w.Write([]byte("[" + ownedService + "," + foreignService + "]"))
			}
		case "/networks":
			_, _ = w.Write([]byte(networkInventory))
		case "/services/web":
			_, _ = w.Write([]byte(ownedService))
		case "/configs/one":
			_, _ = w.Write([]byte(`{"ID":"one","Spec":{"Name":"owned","Labels":{"com.docker.stack.namespace":"demo"},"Data":"AAEC/w=="}}`))
		case "/configs/three":
			_, _ = w.Write([]byte(`{"ID":"three","Spec":{"Name":"foreign","Labels":{"com.docker.stack.namespace":"other"},"Data":"ZnM="}}`))
		default:
			t.Errorf("unexpected Docker read: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	cli, err := client.New(client.WithHost(server.URL), client.WithAPIVersion("1.41"), client.WithHTTPClient(server.Client()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })
	svc := NewService(ServiceParams{
		DockerService: dockerInternal.NewDockerClientService(t.Context(), db, settings, dockerInternal.ClientOptions{}).WithClient(cli),
		EnsureManager: func(context.Context) error { return nil },
	})
	result, err := svc.ObservedCompose(t.Context(), observedComposeOptions{StackName: "demo", AdoptConfigs: true})
	require.NoError(t, err)
	require.Equal(t, map[string]types.SwarmSyncFile{
		"owned": {RelativePath: "files/owned", Content: []byte{0, 1, 2, 255}},
	}, result.OwnedConfigs)
	require.Contains(t, result.ComposeContent, "file: ../files/owned")
	require.Contains(t, result.ComposeContent, "shared:\n        external: true")
	require.Contains(t, result.ComposeContent, "foreign:\n        external: true")
	require.Contains(t, result.ComposeContent, "mode: 288")
	require.Contains(t, result.ComposeContent, "target: /etc/owned")
	require.Contains(t, result.ComposeContent, `uid: "42"`)
	require.Contains(t, result.ComposeContent, `gid: "7"`)

	var rendered struct {
		Networks map[string]struct {
			Name     string `yaml:"name"`
			External bool   `yaml:"external"`
		} `yaml:"networks"`
		Services map[string]struct {
			Networks map[string]struct {
				Aliases []string `yaml:"aliases"`
			} `yaml:"networks"`
		} `yaml:"services"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(result.ComposeContent), &rendered))
	require.Len(t, rendered.Networks, 2)
	require.Equal(t, "traefik-public", rendered.Networks["traefik-public"].Name)
	require.True(t, rendered.Networks["traefik-public"].External)
	require.Equal(t, "demo_default", rendered.Networks["demo_default"].Name)
	require.Equal(t, []string{"web", "api"}, rendered.Services["web"].Networks["traefik-public"].Aliases)
	require.NotContains(t, result.ComposeContent, "overlay-1")
	require.NotContains(t, result.ComposeContent, "overlay-2")

	networkInventory = `[{"Id":"overlay-2","Name":"demo_default"}]`
	_, err = svc.ObservedCompose(t.Context(), observedComposeOptions{StackName: "demo"})
	require.ErrorContains(t, err, "overlay-1")
	require.ErrorContains(t, err, "could not be found")

	networkInventory = `[{"Id":"overlay-1","Name":"demo_default"},{"Id":"overlay-2","Name":"demo_default"}]`
	_, err = svc.ObservedCompose(t.Context(), observedComposeOptions{StackName: "demo"})
	require.ErrorContains(t, err, "demo_default")
	require.ErrorContains(t, err, "ambiguous")

	_, err = svc.ObservedCompose(t.Context(), observedComposeOptions{StackName: "demo_web", ServiceID: "web"})
	require.True(t, errdefs.IsNotFound(err), "a stack-owned service cannot be onboarded independently")
}
