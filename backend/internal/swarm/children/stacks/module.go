package stacks

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

func RegisterRoutes(api huma.API, h *Handler) {
	registerSwarmImageRefresh(api, h)
	registerSharedInputs(api, h)
	registerStackExecution(api, h)
	handlerutil.RegisterSecured(api,
		handlerutil.Operation("reconcile-swarm-stack-import", http.MethodPost, "/agents/{id}/swarm/stacks/{name}/source/reconcile",
			"Reconcile a stack import", "Review or save a repository bundle without deploying it", "Swarm"),
		authz.PermSwarmStacksCreate, h.ReconcileStackImport,
	)
	handlerutil.RegisterSecured(api,
		handlerutil.Operation("get-managed-swarm-storage", http.MethodGet, "/agents/{id}/swarm/managed-storage",
			"Get managed storage", "List saved workload bundles and their storage backend", "Swarm"),
		authz.PermSwarmStacksRead, h.ManagedStorage,
	)
	handlerutil.RegisterSecured(api,
		handlerutil.Operation("prune-swarm-stack-file-versions", http.MethodPost, "/agents/{id}/swarm/stacks/{name}/prune-file-versions",
			"Prune unused file versions", "Remove unreferenced generated configs and secrets", "Swarm"),
		authz.PermSwarmStacksUpdate, h.PruneFileVersions,
	)
	const policyPath = "/agents/{id}/swarm/stacks/{name}/continuous-deployment"
	handlerutil.RegisterSecured(api,
		handlerutil.Operation("get-stack-continuous-deployment", http.MethodGet, policyPath,
			"Get continuous deployment", "Read the saved stack deployment schedule and image policy", "Swarm"),
		authz.PermSwarmStacksRead, h.GetContinuousDeployment,
	)
	handlerutil.RegisterSecured(api,
		handlerutil.Operation("set-stack-continuous-deployment", http.MethodPut, policyPath,
			"Set continuous deployment", "Save the schedule for deploying the managed stack bundle", "Swarm"),
		authz.PermSwarmStacksUpdate, h.SetContinuousDeployment,
	)

	handlerutil.RegisterSecured(api,
		handlerutil.Operation("list-stack-continuous-deployments", http.MethodGet, "/agents/{id}/swarm/continuous-deployments",
			"List continuous deployments", "List saved schedules on this Swarm", "Swarm"),
		authz.PermSwarmStacksRead, h.ListContinuousDeployments,
	)
	handlerutil.RegisterSecured(api,
		handlerutil.Operation("delete-stack-continuous-deployment", http.MethodDelete, policyPath,
			"Remove continuous deployment", "Remove a schedule without changing running workloads", "Swarm"),
		authz.PermSwarmStacksUpdate, h.DeleteContinuousDeployment,
	)

	handlerutil.RegisterSecured(api,
		handlerutil.Operation("list-independent-service-sources", http.MethodGet, "/agents/{id}/swarm/service-sources",
			"List independent Swarm service sources", "List saved service bundles, including stopped services", "Swarm"),
		authz.PermSwarmServicesRead, h.ListIndependentSources,
	)

	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "list-swarm-stacks",
			Method:      http.MethodGet,
			Path:        "/agents/{id}/swarm/stacks",
			Summary:     "List swarm stacks",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
			Metadata: map[string]any{authz.MetaEnvironmentAggregate: true},
		},
		authz.PermSwarmStacksList,
		h.ListStacks,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "deploy-swarm-stack",
			Method:      http.MethodPost,
			Path:        "/agents/{id}/swarm/stacks",
			Summary:     "Deploy swarm stack",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksCreate,
		h.DeployStack,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "get-swarm-stack",
			Method:      http.MethodGet,
			Path:        "/agents/{id}/swarm/stacks/{name}",
			Summary:     "Get swarm stack",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksRead,
		h.GetStack,
	)
	handlerutil.RegisterSecured(
		api,
		handlerutil.Operation("get-swarm-observed-compose", http.MethodGet, "/agents/{id}/swarm/stacks/{name}/observed-compose",
			"Get observed Compose", "Read a Compose projection of a running Swarm stack", "Swarm"),
		authz.PermSwarmStacksRead,
		h.GetObservedCompose,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "get-swarm-stack-source",
			Method:      http.MethodGet,
			Path:        "/agents/{id}/swarm/stacks/{name}/source",
			Summary:     "Get swarm stack source",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksRead,
		h.GetStackSource,
	)
	middleware.RegisterWithPermission(
		api,
		handlerutil.Operation("get-swarm-stack-source-secret", http.MethodGet, "/agents/{id}/swarm/stacks/{name}/source/secret",
			"Reveal a protected stack file", "Read the decrypted value of a saved SOPS file", "Swarm"),
		authz.PermSwarmStacksRead,
		h.GetStackSourceSecret,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "create-swarm-stack-source",
			Method:      http.MethodPost,
			Path:        "/agents/{id}/swarm/stacks/{name}/source",
			Summary:     "Save new swarm stack source",
			Tags:        []string{"Swarm"},
			Security:    handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksCreate,
		h.CreateStackSource,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "update-swarm-stack-source",
			Method:      http.MethodPatch,
			Path:        "/agents/{id}/swarm/stacks/{name}/source",
			Summary:     "Update swarm stack source",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksUpdate,
		h.UpdateStackSource,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "delete-swarm-stack",
			Method:      http.MethodDelete,
			Path:        "/agents/{id}/swarm/stacks/{name}",
			Summary:     "Delete swarm stack",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksDelete,
		h.DeleteStack,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "down-swarm-stack",
			Method:      http.MethodPost,
			Path:        "/agents/{id}/swarm/stacks/{name}/down",
			Summary:     "Bring down swarm stack",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksUpdate,
		h.DownStack,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "up-swarm-stack",
			Method:      http.MethodPost,
			Path:        "/agents/{id}/swarm/stacks/{name}/up",
			Summary:     "Bring up swarm stack",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksUpdate,
		h.UpStack,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "list-swarm-stack-services",
			Method:      http.MethodGet,
			Path:        "/agents/{id}/swarm/stacks/{name}/services",
			Summary:     "List swarm stack services",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksRead,
		h.ListStackServices,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "list-swarm-stack-tasks",
			Method:      http.MethodGet,
			Path:        "/agents/{id}/swarm/stacks/{name}/tasks",
			Summary:     "List swarm stack tasks",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksRead,
		h.ListStackTasks,
	)
	middleware.RegisterWithPermission(
		api,
		huma.Operation{
			OperationID: "render-swarm-stack-config",
			Method:      http.MethodPost,
			Path:        "/agents/{id}/swarm/stacks/config/render",
			Summary:     "Render/validate swarm stack config",
			Tags: []string{
				"Swarm",
			},
			Security: handlerutil.DefaultOperationSecurity(),
		},
		authz.PermSwarmStacksCreate,
		h.RenderStackConfig,
	)
}
