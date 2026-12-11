export type TableIconAlias = keyof typeof import('#lib/icons/index.js');

export type TableIdentityContract = {
	column: string;
	resource: string;
	icon: TableIconAlias | readonly TableIconAlias[];
	navigation: 'available-target' | 'action' | 'none';
};

export type TableContract = { owner: string } & (
	| { kind: 'resource' | 'record'; identity: TableIdentityContract }
	| { kind: 'metadata'; identity: null }
);

// Every production table declares its owning schema; shared renderers forward that contract.
export const tableContracts = {
	'cluster-hosts': {
		owner: 'routes/(app)/swarm/cluster/components/cluster-hosts-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'host', icon: 'AgentIcon', navigation: 'available-target' }
	},
	'project-file-resources': {
		owner: 'routes/(app)/projects/components/project-file-resources.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'dynamic', icon: ['ConfigsIcon', 'SecretsIcon'], navigation: 'action' }
	},

	'release-notes-metadata': { owner: 'lib/components/release-notes-table.svelte', kind: 'metadata', identity: null },
	'related-resources': {
		owner: 'lib/components/resource-detail/related-resource-table.svelte',
		kind: 'resource',
		identity: {
			column: 'name',
			resource: 'dynamic',
			icon: [
				'ContainersIcon',
				'ImagesIcon',
				'NetworksIcon',
				'VolumesIcon',
				'ConfigsIcon',
				'SecretsIcon',
				'LocalFolderComputerIcon'
			],
			navigation: 'available-target'
		}
	},
	'swarm-metadata': {
		owner: 'lib/components/swarm/swarm-kv-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'dynamic', icon: ['ConfigsIcon', 'SecretsIcon'], navigation: 'available-target' }
	},
	'image-vulnerabilities': {
		owner: 'lib/components/vulnerability/vulnerability-scan-panel.svelte',
		kind: 'record',
		identity: { column: 'vulnerabilityId', resource: 'vulnerability', icon: 'SecurityIcon', navigation: 'available-target' }
	},
	agents: {
		owner: 'routes/(app)/agents/components/environment-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'agent', icon: 'AgentIcon', navigation: 'available-target' }
	},
	'container-processes': {
		owner: 'routes/(app)/containers/components/container-processes.svelte',
		kind: 'record',
		identity: { column: 'pid', resource: 'process', icon: 'TerminalIcon', navigation: 'none' }
	},
	containers: {
		owner: 'routes/(app)/containers/components/container-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'container', icon: 'ContainersIcon', navigation: 'available-target' }
	},
	'dashboard-agents': {
		owner: 'routes/(app)/dashboard/components/environments-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'agent', icon: 'AgentIcon', navigation: 'available-target' }
	},
	events: {
		owner: 'routes/(app)/events/components/event-table.svelte',
		kind: 'record',
		identity: { column: 'title', resource: 'event', icon: 'EventsIcon', navigation: 'none' }
	},
	'import-review-files': {
		owner: 'lib/components/swarm/stack-import-review.svelte',
		kind: 'record',
		identity: { column: 'file', resource: 'import file', icon: 'FileTextIcon', navigation: 'none' }
	},
	'repository-import-candidates': {
		owner: 'routes/(app)/gitops/repositories/components/repository-import-browser.svelte',
		kind: 'record',
		identity: {
			column: 'sourceName',
			resource: 'import candidate',
			icon: ['StacksIcon', 'ServicesIcon', 'ProjectsIcon'],
			navigation: 'none'
		}
	},
	'gitops-repositories': {
		owner: 'routes/(app)/gitops/repositories/components/repository-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'repository', icon: 'GitBranchIcon', navigation: 'available-target' }
	},
	'image-builds': {
		owner: 'routes/(app)/images/builds/components/image-build-history-panel.svelte',
		kind: 'record',
		identity: { column: 'tags', resource: 'build', icon: 'TerminalIcon', navigation: 'action' }
	},
	'image-history': {
		owner: 'routes/(app)/images/[imageId]/components/image-history-panel.svelte',
		kind: 'record',
		identity: { column: 'command', resource: 'layer', icon: 'LayersIcon', navigation: 'none' }
	},
	images: {
		owner: 'routes/(app)/images/components/image-table.svelte',
		kind: 'resource',
		identity: { column: 'repo', resource: 'image', icon: 'ImagesIcon', navigation: 'available-target' }
	},
	registries: {
		owner: 'routes/(app)/images/registries/components/registry-table.svelte',
		kind: 'resource',
		identity: { column: 'url', resource: 'registry', icon: 'RegistryIcon', navigation: 'available-target' }
	},
	networks: {
		owner: 'routes/(app)/networks/components/network-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'network', icon: 'NetworksIcon', navigation: 'available-target' }
	},
	'published-ports': {
		owner: 'routes/(app)/networks/ports/components/port-table.svelte',
		kind: 'record',
		identity: { column: 'containerName', resource: 'container', icon: 'ContainersIcon', navigation: 'available-target' }
	},
	'podman-update-agents': {
		owner: 'routes/(app)/podman/autoupdate/+page.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'node', icon: 'NodesIcon', navigation: 'none' }
	},
	'podman-update-reports': {
		owner: 'routes/(app)/podman/autoupdate/+page.svelte',
		kind: 'record',
		identity: { column: 'containerName', resource: 'container', icon: 'ContainersIcon', navigation: 'none' }
	},
	'pod-containers': {
		owner: 'routes/(app)/podman/pods/components/pod-containers.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'container', icon: 'ContainersIcon', navigation: 'available-target' }
	},
	'pod-processes': {
		owner: 'routes/(app)/podman/pods/components/pod-processes.svelte',
		kind: 'record',
		identity: { column: 'pid', resource: 'process', icon: 'TerminalIcon', navigation: 'none' }
	},
	'pod-mounts': { owner: 'routes/(app)/podman/pods/components/pod-resources.svelte', kind: 'metadata', identity: null },
	'pod-devices': { owner: 'routes/(app)/podman/pods/components/pod-resources.svelte', kind: 'metadata', identity: null },
	'pod-metrics': { owner: 'routes/(app)/podman/pods/components/pod-stats.svelte', kind: 'metadata', identity: null },
	pods: {
		owner: 'routes/(app)/podman/pods/components/pods-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'pod', icon: 'ContainersIcon', navigation: 'available-target' }
	},
	quadlets: {
		owner: 'routes/(app)/podman/quadlets/components/quadlets-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'quadlet', icon: 'FileTextIcon', navigation: 'available-target' }
	},
	'podman-secrets': {
		owner: 'routes/(app)/podman/secrets/components/secrets-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'secret', icon: 'SecretsIcon', navigation: 'action' }
	},
	projects: {
		owner: 'routes/(app)/projects/components/projects-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'project', icon: 'ProjectsIcon', navigation: 'available-target' }
	},
	templates: {
		owner: 'routes/(app)/projects/templates/components/template-gallery.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'template', icon: 'TemplateIcon', navigation: 'available-target' }
	},
	'project-variables': {
		owner: 'routes/(app)/projects/variables/components/variable-table.svelte',
		kind: 'resource',
		identity: { column: 'key', resource: 'variable', icon: 'VariableIcon', navigation: 'action' }
	},
	'security-patches': {
		owner: 'routes/(app)/security/components/security-patch-table.svelte',
		kind: 'record',
		identity: { column: 'imageName', resource: 'image', icon: 'ImagesIcon', navigation: 'available-target' }
	},
	'security-vulnerabilities': {
		owner: 'routes/(app)/security/components/security-vulnerability-table.svelte',
		kind: 'record',
		identity: { column: 'vulnerabilityId', resource: 'vulnerability', icon: 'SecurityIcon', navigation: 'available-target' }
	},
	nodes: {
		owner: 'routes/(app)/swarm/nodes/components/nodes-table.svelte',
		kind: 'resource',
		identity: { column: 'hostname', resource: 'node', icon: 'NodesIcon', navigation: 'available-target' }
	},
	services: {
		owner: 'routes/(app)/swarm/services/components/services-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'service', icon: 'ServicesIcon', navigation: 'available-target' }
	},
	'stack-prune-report': {
		owner: 'routes/(app)/swarm/stacks/[name]/prune-report/+page.svelte',
		kind: 'metadata',
		identity: null
	},
	'stack-deployment-rules': {
		owner: 'routes/(app)/swarm/continuous-deployment/+page.svelte',
		kind: 'record',
		identity: { column: 'stackName', resource: 'stack', icon: 'StacksIcon', navigation: 'available-target' }
	},
	stacks: {
		owner: 'routes/(app)/swarm/stacks/components/stacks-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'stack', icon: 'StacksIcon', navigation: 'available-target' }
	},
	tasks: {
		owner: 'routes/(app)/swarm/tasks/components/tasks-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'task', icon: 'TasksIcon', navigation: 'available-target' }
	},
	'api-keys': {
		owner: 'routes/(app)/system/api-keys/components/api-key-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'api-key', icon: 'ApiKeyIcon', navigation: 'action' }
	},
	'federated-credentials': {
		owner: 'routes/(app)/system/authentication/components/federated-credential-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'credential', icon: 'ApiKeyIcon', navigation: 'action' }
	},
	'oidc-mappings': {
		owner: 'routes/(app)/system/authentication/components/oidc-mapping-table.svelte',
		kind: 'record',
		identity: { column: 'claimValue', resource: 'mapping', icon: 'SecurityIcon', navigation: 'action' }
	},
	'managed-storage': {
		owner: 'routes/(app)/system/managed-storage/+page.svelte',
		kind: 'record',
		identity: { column: 'kind', resource: 'storage location', icon: 'LocalFolderComputerIcon', navigation: 'action' }
	},
	'backup-configurations': {
		owner: 'routes/(app)/system/backups/components/backup-policy-table.svelte',
		kind: 'record',
		identity: { column: 'scope', resource: 'backup configuration', icon: 'BackupIcon', navigation: 'none' }
	},
	'resource-backup-history': {
		owner: 'routes/(app)/system/backups/components/resource-backup-schedules.svelte',
		kind: 'record',
		identity: { column: 'resource', resource: 'backup', icon: 'BackupIcon', navigation: 'none' }
	},
	'system-backups': {
		owner: 'routes/(app)/system/backups/components/system-backup-table.svelte',
		kind: 'record',
		identity: { column: 'id', resource: 'backup', icon: 'BackupIcon', navigation: 'action' }
	},
	'backup-destinations': {
		owner: 'routes/(app)/system/backups/s3/components/s3-destination-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'destination', icon: 'CloudStorageIcon', navigation: 'action' }
	},
	'diagnostic-connections': {
		owner: 'routes/(app)/system/diagnostics/+page.svelte',
		kind: 'record',
		identity: { column: 'kind', resource: 'connection', icon: 'ConnectionIcon', navigation: 'none' }
	},
	'diagnostic-actors': {
		owner: 'routes/(app)/system/diagnostics/components/diagnostic-actor-panel.svelte',
		kind: 'record',
		identity: { column: 'actorType', resource: 'actor', icon: 'JobsIcon', navigation: 'none' }
	},
	'diagnostic-goroutines': {
		owner: 'routes/(app)/system/diagnostics/components/diagnostic-goroutine-panel.svelte',
		kind: 'record',
		identity: { column: 'label', resource: 'goroutine', icon: 'CodeIcon', navigation: 'none' }
	},
	roles: {
		owner: 'routes/(app)/system/roles/components/roles-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'role', icon: 'SecurityIcon', navigation: 'action' }
	},
	users: {
		owner: 'routes/(app)/system/users/components/user-table.svelte',
		kind: 'resource',
		identity: { column: 'username', resource: 'user', icon: 'UserIcon', navigation: 'action' }
	},
	webhooks: {
		owner: 'routes/(app)/system/webhooks/components/webhook-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'webhook', icon: 'GlobeIcon', navigation: 'action' }
	},
	'container-updates': {
		owner: 'routes/(app)/updates/components/container-updates-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'container', icon: 'ContainersIcon', navigation: 'available-target' }
	},
	'project-updates': {
		owner: 'routes/(app)/updates/components/project-updates-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'project', icon: 'ProjectsIcon', navigation: 'available-target' }
	},
	'volume-backups': {
		owner: 'routes/(app)/volumes/components/volume-backup-table.svelte',
		kind: 'record',
		identity: { column: 'id', resource: 'backup', icon: 'BackupIcon', navigation: 'action' }
	},
	volumes: {
		owner: 'routes/(app)/volumes/components/volume-table.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'volume', icon: 'VolumesIcon', navigation: 'available-target' }
	},
	'agent-update-plan': {
		owner: 'lib/components/dialogs/update-all-dialog.svelte',
		kind: 'resource',
		identity: { column: 'name', resource: 'node', icon: 'NodesIcon', navigation: 'none' }
	}
} as const satisfies Record<string, TableContract>;

export type TableContractId = keyof typeof tableContracts;
