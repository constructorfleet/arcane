<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQueries, createQuery, useQueryClient } from '@tanstack/svelte-query';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import CodePanel from '#lib/components/code-panel.svelte';
	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import BrowseWorkspace from '#lib/components/workspace-editor/browse-workspace.svelte';
	import { ExternalLinkIcon, FolderOpenIcon, LocalFolderComputerIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout, ResourcePageLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { projectWorkspaceFolderQuery } from '#lib/query/projects.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import { projectService } from '#lib/services/project-service.js';
	import { projectWorkspaceService } from '#lib/services/project-workspace-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { WorkspaceFileEntry } from '#lib/types/workspace.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { readableEnvironments } from '#lib/utils/environments.js';
	import { contextualResourceHref } from '#lib/utils/resource-parent.js';
	import { decodeBase64ToText } from '#lib/utils/swarm-kv.js';
	import { detectWorkspaceFileLanguage, isSopsWorkspaceFile } from '#lib/utils/workspace-files.js';

	const queryClient = useQueryClient();

	type Kind = 'stack' | 'service' | 'compose';
	const relatedPermissions = { stack: 'swarm-stacks:list', service: 'swarm-services:list', compose: 'projects:list' } as const;
	type Workload = { kind: Kind; key: string; name: string; path?: string };
	type Location = {
		id: string;
		kind: Kind;
		env: string;
		scope: string;
		path: string;
		backend: 'git' | 'filesystem';
		branch?: string;
		repoId?: string;
		bundles: Workload[];
	};
	const swarm = createQuery(() => swarmEnvironmentsQueryOptions('swarm-stacks:read'));
	const projectScopes = $derived(readableEnvironments('projects:list'));
	const swarmScopes = $derived(swarm.data?.environments ?? []);
	const selectedLocation = $derived(page.url.searchParams.get('location') ?? '');
	const bundleKey = $derived(page.url.searchParams.get('bundle') ?? '');
	const folder = $derived(page.url.searchParams.get('folder') ?? '');
	const file = $derived(page.url.searchParams.get('file') ?? '');
	const inventoryUrl = $derived.by(() => {
		const url = new URL(page.url.href);
		for (const key of ['location', 'bundle', 'folder', 'file']) url.searchParams.delete(key);
		return url.pathname + url.search;
	});
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: -1 } });

	const inventories = createQueries(() => ({
		queries: swarmScopes.map(({ id }) => ({
			queryKey: ['managed-storage', id],
			queryFn: () => swarmService.getManagedStorage(id)
		}))
	}));
	const roots = createQueries(() => ({
		queries: projectScopes.map(({ id }) => ({
			queryKey: ['managed-storage-project-roots', id],
			queryFn: async () => {
				const [directories, projects] = await Promise.all([
					projectService.getProjectDirectories(id, 'projects'),
					projectService.getProjectsForEnvironment(id, { pagination: { page: 1, limit: -1 } })
				]);
				return { directories, projects: projects.data.filter((item) => !item.isDiscovered) };
			}
		}))
	}));

	const locations = $derived.by(() => {
		const rows: Location[] = [];
		for (const [i, scope] of swarmScopes.entries()) {
			const data = inventories[i]?.data;
			if (!data) continue;
			const git = data.backend === 'git';
			for (const kind of ['stack', 'service'] as const) {
				if (kind === 'service' && !hasPermission('swarm-services:read', scope.id)) continue;
				const path = kind === 'stack' ? data.stackDirectory : data.serviceDirectory;
				const names = kind === 'stack' ? data.stacks : data.services;
				rows.push({
					id: `${kind}:${scope.id}`,
					kind,
					env: scope.id,
					scope: swarmScopes.length > 1 ? scope.name : '',
					path: git && path.startsWith(data.directory + '/') ? path.slice(data.directory.length + 1) : path,
					backend: git ? 'git' : 'filesystem',
					branch: data.branch,
					repoId: data.repositoryId,
					bundles: names.map((name) => ({ kind, name, key: name, path: `${path}/${name}` }))
				});
			}
		}
		for (const [i, scope] of projectScopes.entries()) {
			const data = roots[i]?.data;
			if (!data) continue;
			const byPath = new Map<string, Workload[]>();
			for (const directory of data.directories) {
				if (directory.enabled) byPath.set(directory.containerPath, []);
			}
			for (const project of data.projects) {
				const paths = [...byPath.keys()].filter((path) => project.path.startsWith(path + '/'));
				const root = paths.sort((left, right) => right.length - left.length)[0] ?? project.path;
				const bundles = byPath.get(root) ?? [];
				bundles.push({ kind: 'compose', name: project.name, key: project.id, path: project.path });
				byPath.set(root, bundles);
			}
			for (const [path, bundles] of byPath) {
				rows.push({
					id: `compose:${scope.id}:${path}`,
					kind: 'compose',
					env: scope.id,
					scope: scope.name,
					path,
					bundles,
					backend: 'filesystem'
				});
			}
		}
		return rows;
	});
	const repositoryFilter = $derived(page.url.searchParams.get('repository'));
	const visibleLocations = $derived(repositoryFilter ? locations.filter(({ repoId }) => repoId === repositoryFilter) : locations);
	const items = $derived({
		data: visibleLocations,
		pagination: { currentPage: 1, totalPages: 1, totalItems: visibleLocations.length, itemsPerPage: visibleLocations.length }
	});
	const location = $derived(locations.find((item) => item.id === selectedLocation));
	const env = $derived(location?.env ?? '');
	const selection = $derived(location?.bundles.find(({ kind, key }) => `${kind}:${key}` === bundleKey));
	const repository = createQuery(() => ({
		queryKey: ['git-repository', location?.repoId],
		queryFn: () => gitRepositoryService.getRepository(location!.repoId!),
		enabled: !!location?.repoId && hasPermission('git-repositories:read', '')
	}));

	function kindName(kind: Kind) {
		if (kind === 'stack') return m.swarm_stacks_title();
		if (kind === 'service') return m.services();
		return m.projects_title();
	}

	function navigate(locationId: string, bundle = '', directory = '', document = '') {
		const url = new URL(page.url.href);
		for (const [key, value] of Object.entries({ location: locationId, bundle, folder: directory, file: document })) {
			if (value) url.searchParams.set(key, value);
			else url.searchParams.delete(key);
		}
		void goto(url);
	}

	function browse(item: Location) {
		navigate(item.id);
	}

	function repositoryHref(id: string) {
		return contextualResourceHref(resolve('/(app)/gitops/repositories/[id]', { id }), page.url.href);
	}

	function related(item: Location) {
		if (item.kind === 'compose') return resolve('/(app)/projects') + '?' + new URLSearchParams({ env: item.env });
		return (
			resolve(item.kind === 'stack' ? '/(app)/swarm/stacks' : '/(app)/swarm/services') +
			'?' +
			new URLSearchParams({ env: item.env })
		);
	}

	const columns = [
		{ accessorKey: 'kind', title: m.storage_bundle_kind(), cell: NameCell },
		{ accessorKey: 'backend', title: m.managed_storage_type(), cell: BackendCell },
		{ accessorKey: 'path', title: m.managed_storage_path(), cell: PathCell },
		{ id: 'bundles', title: m.managed_storage_bundle_count(), cell: CountCell }
	] satisfies ColumnSpec<Location>[];
	const projectId = $derived(selection?.kind === 'compose' ? selection.key : '');
	const workspace = createQuery(() => ({
		...projectWorkspaceFolderQuery(env, projectId, folder),
		enabled: !!projectId && hasPermission('projects:read', env)
	}));
	const swarmBundle = createQuery(() => ({
		queryKey: ['managed-storage-bundle', env, selection?.kind, selection?.key],
		queryFn: () => swarmService.getStackSource(selection!.key, env, selection!.kind === 'service'),
		enabled: !!selection && selection.kind !== 'compose'
	}));
	const failure = $derived(
		swarm.error ??
			inventories.find((item) => item.error)?.error ??
			roots.find((item) => item.error)?.error ??
			workspace.error ??
			swarmBundle.error
	);

	function fileEntry(path: string, isDirectory = false): WorkspaceFileEntry {
		return {
			path,
			relativePath: path,
			name: path.split('/').at(-1) ?? path,
			isDirectory,
			size: 0,
			modTime: '',
			isSymlink: false,
			editable: false
		};
	}

	function swarmFilesInFolder(path: string): WorkspaceFileEntry[] {
		const source = swarmBundle.data;
		if (!source) return [];
		const files = [
			fileEntry(source.composePath ?? 'compose.yaml'),
			...(source.overrideContent ? [fileEntry('compose.override.yaml')] : []),
			...(source.files ?? [])
				.filter(({ relativePath, needsSopsKey }) => isVisibleFile(relativePath) && !needsSopsKey)
				.map(({ relativePath }) => fileEntry(relativePath))
		];
		const entries = new Map<string, WorkspaceFileEntry>();
		const prefix = path ? path + '/' : '';
		for (const file of files) {
			if (!file.path.startsWith(prefix)) continue;
			const rest = file.path.slice(prefix.length);
			if (!rest) continue;
			const first = rest.split('/')[0];
			const path = prefix + first;
			entries.set(path, rest.includes('/') ? fileEntry(path, true) : file);
		}
		return [...entries.values()];
	}

	const browserFiles = $derived.by(() => {
		if (!selection) {
			return (location?.bundles ?? []).map((item) => ({ ...fileEntry(`${item.kind}:${item.key}`, true), name: item.name }));
		}
		if (selection.kind === 'compose') return visibleWorkspaceFiles(workspace.data?.files ?? []);
		return swarmFilesInFolder(folder);
	});

	function visibleWorkspaceFiles(files: WorkspaceFileEntry[]): WorkspaceFileEntry[] {
		return files.filter(({ isSymlink, relativePath }) => !isSymlink && isVisibleFile(relativePath));
	}

	async function loadFolder(path: string): Promise<WorkspaceFileEntry[]> {
		if (!projectId) return swarmFilesInFolder(path);
		const response = await queryClient.fetchQuery(projectWorkspaceFolderQuery(env, projectId, path));
		return visibleWorkspaceFiles(response.files);
	}

	const projectFile = createQuery(() => ({
		queryKey: ['managed-storage-file', env, projectId, file],
		queryFn: () => projectWorkspaceService.getWorkspaceFile(projectId, file, env),
		enabled: !!projectId && !!file && isVisibleFile(file) && hasPermission('projects:read', env),
		gcTime: 0
	}));

	function isVisibleFile(path: string) {
		return !path.split('/').some((part) => part === 'secrets' || part === '.env' || part.startsWith('.env.'));
	}

	const fileContent = $derived.by(() => {
		if (!file || !isVisibleFile(file)) return undefined;
		if (projectId) {
			const entry = projectFile.data;
			return entry && !entry.protected ? entry.content : undefined;
		}
		const source = swarmBundle.data;
		if (!source) return undefined;
		if (file === (source.composePath ?? 'compose.yaml')) return source.composeContent;
		if (file === 'compose.override.yaml' && source.overrideContent) return source.overrideContent;
		const entry = source.files?.find((candidate) => candidate.relativePath === file);
		if (!entry?.content || entry.needsSopsKey) return undefined;
		const text = decodeBase64ToText(entry.content);
		return isSopsWorkspaceFile(text) || text.includes('\0') ? undefined : text;
	});

	function openFolder(path: string) {
		if (!selection) {
			if (location?.bundles.some(({ kind, key }) => `${kind}:${key}` === path)) navigate(selectedLocation, path);
			else if (!path) void goto(inventoryUrl);
		} else if (!path && !folder) {
			navigate(selectedLocation);
		} else {
			navigate(selectedLocation, bundleKey, path);
		}
	}
</script>

{#snippet NameCell({ item }: { item: Location })}
	<TableIdentityCell icon={LocalFolderComputerIcon}>
		<button class="text-primary hover:underline" onclick={() => browse(item)}>{kindName(item.kind)}</button>
		{#if item.scope}<span class="block text-xs text-muted-foreground">{item.scope}</span>{/if}
	</TableIdentityCell>
{/snippet}

{#snippet BackendCell({ item }: { item: Location })}
	{item.backend === 'git' ? m.git_storage() : m.filesystem_storage()}
	{#if item.branch}<span class="block text-xs text-muted-foreground">{item.branch}</span>{/if}
{/snippet}

{#snippet PathCell({ item }: { item: Location })}
	<div class="flex items-center gap-1">
		<code class="text-xs">{item.path}</code>
		<CopyButton text={item.path} />
	</div>
{/snippet}

{#snippet CountCell({ item }: { item: Location })}
	{item.bundles.length}
{/snippet}

{#snippet MobileCard({ item }: { item: Location })}
	<UniversalMobileCard
		{item}
		icon={{ component: LocalFolderComputerIcon }}
		title={() => kindName(item.kind)}
		subtitle={() => item.scope}
		fields={[
			{
				label: m.managed_storage_type(),
				getValue: () => (item.backend === 'git' ? m.git_storage() : m.filesystem_storage()),
				show: true
			},
			{ label: m.managed_storage_path(), getValue: () => item.path, show: true },
			{ label: m.managed_storage_bundle_count(), getValue: () => String(item.bundles.length), show: true }
		]}
		rowActions={RowActions}
	/>
{/snippet}

{#snippet RowActions({ item }: { item: Location })}
	<RowActionsMenu name={kindName(item.kind)}>
		{#if item.repoId && hasPermission('git-repositories:read', '')}
			<DropdownMenu.Item onclick={() => goto(repositoryHref(item.repoId!))}
				><ExternalLinkIcon class="size-4" />{m.common_view_details()}</DropdownMenu.Item
			>
		{/if}
		{#if hasPermission(relatedPermissions[item.kind], item.env)}
			<DropdownMenu.Sub>
				<DropdownMenu.SubTrigger>{m.related_resources()}</DropdownMenu.SubTrigger>
				<DropdownMenu.SubContent>
					<DropdownMenu.Item onclick={() => goto(related(item))}>{kindName(item.kind)}</DropdownMenu.Item>
				</DropdownMenu.SubContent>
			</DropdownMenu.Sub>
		{/if}
		<DropdownMenu.Item onclick={() => browse(item)}
			><FolderOpenIcon class="size-4" />{m.managed_storage_browse()}</DropdownMenu.Item
		>
	</RowActionsMenu>
{/snippet}

{#if selectedLocation}
	<ResourceDetailLayout
		title={selection?.name ?? (location ? kindName(location.kind) : m.managed_storage())}
		backUrl={inventoryUrl}
		icon={LocalFolderComputerIcon}
	>
		{#if failure}<p role="alert">{extractApiErrorMessage(failure)}</p>{/if}
		{#if repository.data}
			<a class="text-primary hover:underline" href={repositoryHref(repository.data.id)}>{repository.data.name}</a>
		{/if}
		{#if location}
			{#key `${selectedLocation}:${bundleKey}:${folder}`}
				<BrowseWorkspace
					rootLabel={selection?.name ?? kindName(location.kind)}
					{folder}
					{file}
					files={browserFiles}
					onNavigate={openFolder}
					loadFolder={selection ? loadFolder : undefined}
					onOpen={selection ? (path) => navigate(selectedLocation, bundleKey, folder, path) : undefined}
				>
					{#snippet document()}
						{#if fileContent !== undefined}
							<CodePanel
								title={file}
								value={fileContent}
								language={detectWorkspaceFileLanguage(file, fileContent)}
								variant="plain"
								autoHeight
								statusBar={false}
								readOnly
							/>
						{:else if projectFile.isError}
							<p role="alert">{projectFile.error.message}</p>
						{:else if projectFile.isFetching}
							<p role="status">{m.common_loading()}</p>
						{:else}
							<p class="p-4 text-sm text-muted-foreground">{file ? m.storage_read_only() : m.volumes_workspace_select_file()}</p>
						{/if}
					{/snippet}
				</BrowseWorkspace>
			{/key}
		{:else if !failure}
			<p role="status">{m.common_loading()}</p>
		{/if}
	</ResourceDetailLayout>
{:else}
	<ResourcePageLayout
		title={m.managed_storage()}
		subtitle={m.managed_storage_description()}
		actionButtons={readableEnvironments('environment-settings:read').length
			? [
					{
						id: 'storage-settings',
						action: 'edit',
						label: m.storage_settings_action(),
						href: resolve('/(app)/system/managed-storage/settings')
					}
				]
			: []}
		statCards={[]}
	>
		{#snippet mainContent()}
			<div class="space-y-4">
				{#if failure}<p role="alert">{extractApiErrorMessage(failure)}</p>{/if}
				<ArcaneTable
					contract="managed-storage"
					{items}
					{columns}
					bind:requestOptions
					rowActions={RowActions}
					mobileCard={MobileCard}
					selectionDisabled
					withoutSearch
					withoutPagination
					listOnly
					allowMobileList
				>
					{#snippet emptyState()}<p>{m.managed_storage_empty()}</p>{/snippet}
				</ArcaneTable>
			</div>
		{/snippet}
	</ResourcePageLayout>
{/if}
