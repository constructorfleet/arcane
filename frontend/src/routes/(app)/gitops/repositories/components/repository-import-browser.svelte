<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ArrowLeftIcon, ProjectsIcon, ServicesIcon, StacksIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { gitRepositoryListQuery } from '#lib/query/git-repositories.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { useRepositoryUses } from '#lib/query/repository-uses.svelte.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import { projectService } from '#lib/services/project-service.js';
	import { swarmService, type StackGitImportReview, type StackGitImportRequest } from '#lib/services/swarm-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import type { GitBranchesResponse, GitRepository } from '#lib/types/gitops.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { readableEnvironments } from '#lib/utils/environments.js';
	import { composeResourceLabel } from '#lib/utils/resource-actions.js';
	import { previousResourcePath, resourceDetailHref } from '#lib/utils/resource-navigation.js';

	let {
		id,
		kind = 'stack',
		chooseRepository = false,
		initialRepository,
		branchOptions,
		loadError
	}: {
		id: string;
		kind?: 'stack' | 'service' | 'compose';
		chooseRepository?: boolean;
		initialRepository?: GitRepository;
		branchOptions: GitBranchesResponse['branches'];
		loadError: string;
	} = $props();

	const queryClient = useQueryClient();
	const repositoryUses = useRepositoryUses();
	const repositories = createQuery(() => ({
		...gitRepositoryListQuery({ pagination: { page: 1, limit: -1 } }),
		enabled: chooseRepository
	}));
	const repository = $derived(
		chooseRepository ? repositories.data?.data.find((candidate) => candidate.id === id) : initialRepository
	);
	const repositoryOptions = $derived(
		(repositories.data?.data ?? [])
			.filter(
				({ id, enabled, uses }) =>
					enabled &&
					(uses?.includes('import') ??
						(!repositoryUses.storageRepositoryIds.has(id) && !repositoryUses.backupRepositoryIds.has(id)))
			)
			.map(({ id, name }) => ({ value: id, label: name }))
	);
	const managerQuery = createQuery(() => ({
		...swarmEnvironmentsQueryOptions('swarm-stacks:create'),
		enabled: kind !== 'compose'
	}));
	const environments = $derived(
		(managerQuery.data?.managers ?? []).filter(({ id }) => kind !== 'service' || hasPermission('swarm-services:create', id))
	);
	let target = $state(untrack(() => page.url.searchParams.get('env') ?? ''));
	const env = $derived(
		kind === 'compose' ? '0' : environments.some(({ id }) => id === target) ? target : (environments[0]?.id ?? '')
	);
	const chosenBranch = $derived(page.url.searchParams.get('branch') ?? '');
	const branch = $derived(
		branchOptions.find(({ name }) => name === chosenBranch)?.name ||
			branchOptions.find(({ isDefault }) => isDefault)?.name ||
			branchOptions[0]?.name ||
			''
	);
	const nameLabel = $derived(
		kind === 'compose'
			? m.compose_import_project_name()
			: kind === 'service'
				? m.swarm_service_import_name()
				: m.swarm_stack_import_stack_name()
	);
	const resource = $derived(composeResourceLabel(kind));
	const resourceIcon = $derived({ stack: StacksIcon, service: ServicesIcon, compose: ProjectsIcon }[kind]);
	const importTitle = $derived({ stack: m.import_stacks, service: m.import_services, compose: m.import_projects }[kind]());
	const reviewLabels = $derived({
		saved: m.git_stack_review_saved,
		observed: kind === 'service' ? m.git_service_review_existing : m.git_stack_review_existing,
		new: kind === 'service' ? m.git_service_review_new : m.git_stack_review_new
	});
	const title = $derived(
		!chooseRepository && repository ? m.git_repository_stacks_title({ repository: repository.name }) : importTitle
	);

	function selectBranch(name: string) {
		const url = new URL(page.url.href);
		url.searchParams.set('branch', name);
		void goto(url, { replaceState: true });
	}

	function selectRepository(repositoryId: string) {
		const url = new URL(page.url.href);
		url.searchParams.set('repository', repositoryId);
		url.searchParams.delete('branch');
		if (env) url.searchParams.set('env', env);
		void goto(url, { replaceState: true });
	}
	type ImportEntry = {
		id: string;
		path: string;
		sourceName: string;
		name: string;
		status?: 'saved' | 'failed';
		error?: string;
		savedEnv?: string;
		savedProjectId?: string;
		needsSopsKey?: boolean;
	};

	let loadedBranch = $state('');
	let entries = $state<ImportEntry[]>([]);
	let selectedIds = $state<string[]>([]);
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: -1 } });
	const items = $derived({
		data: loadedBranch === branch ? entries : [],
		pagination: { currentPage: 1, totalPages: 1, totalItems: entries.length, itemsPerPage: entries.length }
	});
	const columns = $derived([
		{ accessorKey: 'sourceName', title: resource, cell: SourceResource },
		{ accessorKey: 'name', title: nameLabel, cell: DestinationName }
	] satisfies ColumnSpec<ImportEntry>[]);

	let revision = $state<string>();
	let importing = $state(false);
	let sourceIdentity = $state('');
	let reviewedIdentity = $state('');
	let reviewed = $state<{ entry: ImportEntry; request: StackGitImportRequest; review: StackGitImportReview }[]>([]);
	const storage = createQuery(() => ({
		queryKey: ['managed-storage', env],
		queryFn: () => swarmService.getManagedStorage(env),
		enabled: kind !== 'compose' && !!env && readableEnvironments('swarm-stacks:read').some(({ id }) => id === env)
	}));
	const used = $derived(new Set((kind === 'service' ? storage.data?.services : storage.data?.stacks) ?? []));
	const badNames = $derived.by(() => {
		const counts = new Map<string, number>();
		for (const entry of entries) {
			if (entry.status !== 'saved') counts.set(entry.name, (counts.get(entry.name) ?? 0) + 1);
		}
		return new Set(
			entries
				.filter(
					({ name, status }) =>
						status !== 'saved' &&
						(!/^[a-z0-9][a-z0-9_-]{0,127}$/.test(name) || (kind === 'compose' && used.has(name)) || (counts.get(name) ?? 0) > 1)
				)
				.map(({ id }) => id)
		);
	});
	function canImportEntry(entry: ImportEntry) {
		return entry.status !== 'saved' && !badNames.has(entry.id);
	}

	const eligible = $derived(entries.filter(canImportEntry));
	const selected = $derived(eligible.filter(({ id }) => selectedIds.includes(id)));
	$effect(() => {
		const eligibleIds = new Set(eligible.map(({ id }) => id));
		const current = untrack(() => selectedIds);
		const next = current.filter((id) => eligibleIds.has(id));
		if (current.length !== next.length) selectedIds = next;
	});
	const isDatastore = $derived(repositoryUses.storageRepositoryIds.has(id));
	const isBackup = $derived(repositoryUses.backupRepositoryIds.has(id));
	const canOnboard = $derived(
		!!env &&
			!settingsStore.readOnly &&
			hasPermission('git-repositories:read', '') &&
			(kind !== 'compose' || hasPermission('projects:create', env)) &&
			repository?.enabled === true &&
			(repository.uses?.includes('import') ?? (!repositoryUses.pending && !isDatastore && !isBackup))
	);
	const discovery = createQuery(() => ({
		queryKey: ['repository-import-candidates', id, branch, kind] as const,
		queryFn: async ({ queryKey: [, repositoryId, sourceBranch, sourceKind] }) => ({
			...(await gitRepositoryService.browseFiles(repositoryId, sourceBranch, undefined, {
				importKind: sourceKind === 'compose' ? 'project' : sourceKind
			})),
			sourceBranch
		}),
		enabled: canOnboard && !!branch,
		retry: false,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false
	}));
	const sourceDirectories = new Map<string, typeof kind>([
		['stacks', 'stack'],
		['services', 'service'],
		['projects', 'compose']
	]);
	const scanning = $derived(canOnboard && !!branch && discovery.isFetching);
	let appliedDiscovery = '';

	$effect(() => {
		const result = discovery.data;
		const sourceBranch = branch;
		const repositoryName = repository?.name;
		if (!result || result.sourceBranch !== sourceBranch || !repositoryName) return;
		const resultKey = `${sourceBranch}:${discovery.dataUpdatedAt}`;
		if (appliedDiscovery === resultKey) return;
		appliedDiscovery = resultKey;
		entries = result.files.flatMap(({ path, composeServiceCount }) => {
			const segments = path.split('/');
			segments.pop();
			const declaredKind = sourceDirectories.get(segments[0] ?? '');
			if (declaredKind) {
				if (declaredKind !== kind || segments.length < 2) return [];
				segments.shift();
			}
			if (segments.length > 1 && segments.at(-1) === 'compose') segments.pop();
			if (kind === 'stack' && !segments.length) return [];
			if (kind === 'service' && composeServiceCount !== undefined && composeServiceCount !== 1) return [];
			const sourceName = segments.at(-1) || repositoryName;
			const name = sourceName
				.toLowerCase()
				.replace(/[^a-z0-9_-]+/g, '-')
				.replace(/^[^a-z0-9]+/, '');
			return [{ id: path, path, sourceName, name }];
		});
		selectedIds = [];
		revision = result.revision;
		loadedBranch = sourceBranch;
	});
	const ready = $derived(
		canOnboard &&
			!!loadedBranch &&
			loadedBranch === branch &&
			!scanning &&
			!discovery.isError &&
			!importing &&
			(!storage.isEnabled || !storage.isPending)
	);
	const repositoriesHref = resolve('/(app)/gitops/repositories');
	const backHref = $derived(previousResourcePath(page.url.href, repositoriesHref));
	const backLabel = $derived(backHref.split('?')[0] === repositoriesHref ? m.git_repositories_back() : m.common_back());
	const roleActions = $derived<ActionButton[]>([
		...(isDatastore
			? [
					{
						id: 'managed-storage',
						action: 'base' as const,
						label: m.managed_storage(),
						placement: 'primary' as const,
						onclick: () => goto(`${resolve('/(app)/system/managed-storage')}?repository=${encodeURIComponent(id)}`)
					}
				]
			: []),
		...(isBackup
			? [
					{
						id: 'backups',
						action: 'base' as const,
						label: m.system_backups_title(),
						placement: 'primary' as const,
						onclick: () => goto(`${resolve('/(app)/system/backups')}?source=resources&repository=${encodeURIComponent(id)}`)
					}
				]
			: [])
	]);
	const actionButtons = $derived<ActionButton[]>(
		canOnboard
			? [
					...(environments.length > 1
						? [
								{
									id: 'destination',
									action: 'base' as const,
									label: m.git_stack_save_destination(),
									disabled: importing,
									menuItems: environments.map(({ id, name }) => ({
										id,
										label: name,
										disabled: id === env,
										onclick: () => {
											target = id;
											selectedIds = [];
											entries = entries.map(({ id, path, sourceName, name }) => ({ id, path, sourceName, name }));
										}
									}))
								}
							]
						: []),
					{
						id: 'import',
						action: 'pull',
						label: m.import(),
						placement: 'primary',
						disabled: !ready || !selected.length,
						loading: importing,
						onclick: () => importEntries(selected)
					}
				]
			: roleActions
	);

	function importEntries(list: ImportEntry[]) {
		return kind === 'compose' ? saveEntries(list) : reviewEntries(list);
	}

	async function saveEntries(list: ImportEntry[]) {
		if (!ready || !list.length || list.some(({ id, status }) => badNames.has(id) || status === 'saved')) return;
		importing = true;
		try {
			for (const entry of list) {
				try {
					const request = { repositoryId: id, branch, composePath: entry.path, ...(revision ? { revision } : {}) };
					if (kind === 'compose') {
						const saved = await projectService.importGitSource(env, { ...request, projectName: entry.name });
						entry.savedProjectId = saved.id;
					} else {
						const review = reviewed.find(({ entry: candidate }) => candidate.id === entry.id);
						const saved = await swarmService.importStackSource(env, {
							...(review?.request ?? request),
							...(review ? { reviewRevision: review.review.revision } : {}),
							...(review && reviewedIdentity ? { sopsAgeIdentity: reviewedIdentity } : {}),
							stackName: entry.name,
							...(kind === 'service' ? { serviceSource: true } : {})
						});
						entry.needsSopsKey = saved.files?.some((file) => file.needsSopsKey);
					}
					entry.status = 'saved';
					entry.savedEnv = env;
					selectedIds = selectedIds.filter((id) => id !== entry.id);
				} catch (cause) {
					entry.status = 'failed';
					entry.error = extractApiErrorMessage(cause);
				}
			}
			clearReview();
			if (storage.isEnabled) await storage.refetch();
			if (kind === 'compose') void queryClient.invalidateQueries({ queryKey: queryKeys.projects.all });
		} finally {
			importing = false;
		}
	}

	async function reviewEntries(list: ImportEntry[], identity = '') {
		if (!ready || !list.length || importing || list.some(({ id }) => badNames.has(id))) return;
		importing = true;
		const results: typeof reviewed = [];
		const pendingIdentity = identity.trim();
		try {
			for (const entry of list) {
				const request = {
					repositoryId: id,
					branch,
					composePath: entry.path,
					stackName: entry.name,
					...(kind === 'service' ? { serviceSource: true } : {}),
					...(revision ? { revision } : {})
				};
				try {
					const review = await swarmService.reviewImportedStack(env, {
						...request,
						...(pendingIdentity ? { sopsAgeIdentity: pendingIdentity } : {})
					});
					results.push({ entry, request, review });
					entry.status = undefined;
					entry.error = undefined;
				} catch (cause) {
					entry.status = 'failed';
					entry.error = extractApiErrorMessage(cause);
				}
			}
			reviewed = results;
			reviewedIdentity = pendingIdentity;
			sourceIdentity = '';
		} finally {
			importing = false;
		}
	}

	function clearReview() {
		reviewed = [];
		reviewedIdentity = '';
		sourceIdentity = '';
	}

	function savedPath(entry: ImportEntry) {
		const query = new URLSearchParams({ env: entry.savedEnv ?? env });
		if (kind === 'service') {
			query.set('fromStack', entry.name);
			query.set('serviceSource', '1');
			return resourceDetailHref(`${resolve('/(app)/swarm/services/source')}?${query}`);
		}
		query.set('tab', 'compose');
		const path =
			kind === 'compose' && entry.savedProjectId
				? resolve('/(app)/projects/[projectId]', { projectId: entry.savedProjectId })
				: resolve('/(app)/swarm/stacks/[name]', { name: entry.name });
		return resourceDetailHref(`${path}?${query}`);
	}
</script>

{#snippet SourceResource({ item }: { item: ImportEntry })}
	<TableIdentityCell icon={resourceIcon}>
		<span class="break-all">{item.sourceName}</span>
		{#snippet secondary()}<span class="text-sm break-all text-muted-foreground" title={item.path}>{item.path}</span>{/snippet}
	</TableIdentityCell>
{/snippet}

{#snippet DestinationName({ item }: { item: ImportEntry })}
	{#if item.status === 'saved'}
		<a class="text-primary hover:underline" href={savedPath(item)}>{m.imported_stack()} · {item.name}</a>
		{#if item.needsSopsKey}<p class="text-sm text-muted-foreground">{m.swarm_secret_needs_sops_key()}</p>{/if}
	{:else}
		<Input aria-label={nameLabel} bind:value={item.name} disabled={importing} />
		{#if badNames.has(item.id)}<p class="text-sm text-destructive">{m.stack_name_conflict()}</p>{/if}
		{#if item.status === 'failed'}<p role="alert" class="text-sm text-destructive">{item.error}</p>{/if}
	{/if}
{/snippet}

{#snippet RowActions({ item }: { item: ImportEntry })}
	<RowActionsMenu name={item.sourceName}>
		{#if item.status === 'saved'}
			<DropdownMenu.Item onclick={() => goto(savedPath(item))}>{m.common_view_details()}</DropdownMenu.Item>
		{:else}
			<DropdownMenu.Item disabled={!ready || badNames.has(item.id)} onclick={() => importEntries([item])}>
				{m.import()}
			</DropdownMenu.Item>
		{/if}
	</RowActionsMenu>
{/snippet}

{#snippet MobileCard({ item }: { item: ImportEntry })}
	<UniversalMobileCard {item} icon={{ component: resourceIcon }} title={() => item.sourceName} rowActions={RowActions}>
		<p class="text-sm break-all text-muted-foreground">{item.path}</p>
		{@render DestinationName({ item })}
	</UniversalMobileCard>
{/snippet}

<ResourcePageLayout
	{title}
	subtitle={canOnboard && branchOptions.length === 1 ? branch : undefined}
	actionButtons={reviewed.length ? [] : actionButtons}
>
	{#snippet leading()}
		<ArcaneButton
			action="base"
			tone="outline"
			icon={ArrowLeftIcon}
			customLabel={backLabel}
			size="icon"
			onclick={() => goto(backHref)}
		/>
	{/snippet}
	{#snippet mainContent()}
		{#if reviewed.length}
			<section class="flex flex-col gap-4" aria-label={m.git_stack_review_title()}>
				<h2 class="text-lg font-semibold">{m.git_stack_review_title()}</h2>
				<p class="text-sm text-muted-foreground">{m.git_stack_review_hint()}</p>
				{#each reviewed as { entry, review } (entry.id)}
					<div class="rounded-md border p-4">
						<h3 class="font-medium break-all">{entry.name}</h3>
						<p>{reviewLabels[review.match]()}</p>
						{#if review.differences.length}
							<p class="mt-2 font-medium">{m.git_stack_review_differences()}</p>
							<ul class="list-disc pl-5">
								{#each review.differences as item (item)}<li class="break-all">{item}</li>{/each}
							</ul>
						{/if}
						{#if review.outstanding.length}
							<p class="mt-2 font-medium">{m.git_stack_review_outstanding()}</p>
							<ul class="list-disc pl-5">
								{#each review.outstanding as item (item)}<li class="break-all">{item}</li>{/each}
							</ul>
						{/if}
					</div>
				{/each}
				{#if reviewed.some(({ review }) => review.outstanding.some((file) => file.startsWith('secrets/')))}
					<div class="flex flex-wrap items-end gap-2">
						<label class="grid max-w-md gap-2">
							<span>{m.git_stack_import_age_identity()}</span>
							<Input type="password" bind:value={sourceIdentity} autocomplete="off" disabled={importing} />
						</label>
						<ArcaneButton
							action="base"
							tone="outline"
							customLabel={m.git_stack_review_with_key()}
							disabled={importing || !sourceIdentity.trim()}
							onclick={() =>
								reviewEntries(
									reviewed.map(({ entry }) => entry),
									sourceIdentity
								)}
						/>
					</div>
				{/if}
				<div class="flex flex-wrap gap-2">
					<ArcaneButton action="base" tone="outline" customLabel={m.common_cancel()} disabled={importing} onclick={clearReview} />
					<ArcaneButton
						action="save"
						customLabel={m.import()}
						loading={importing}
						onclick={() => saveEntries(reviewed.map(({ entry }) => entry))}
					/>
				</div>
			</section>
		{:else if chooseRepository}
			<div class="max-w-md">
				<SearchableSelect
					items={repositoryOptions}
					value={id}
					aria-label={m.git_sync_repository()}
					selectText={repositories.isPending ? m.common_loading() : m.git_sync_repository()}
					disabled={importing}
					onSelect={selectRepository}
				/>
			</div>
			{#if !id && repositories.isSuccess && !repositoryOptions.length}<p>{m.git_repository_no_import_sources()}</p>{/if}
		{/if}
		{#if !isDatastore && !isBackup}
			{#if loadError || repositories.isError}<p role="alert">{loadError || extractApiErrorMessage(repositories.error)}</p>{/if}
		{/if}
		{#if canOnboard && !reviewed.length}
			{#if branchOptions.length > 1}
				<div class="max-w-md">
					<SearchableSelect
						items={branchOptions.map(({ name }) => ({ value: name, label: name }))}
						value={branch}
						aria-label={m.git_sync_branch()}
						onSelect={selectBranch}
						disabled={importing}
					/>
				</div>
			{/if}
			{#if scanning}
				<p role="status">{m.git_repository_scanning()}</p>
			{:else if discovery.isError}
				<p role="alert">{extractApiErrorMessage(discovery.error)}</p>
				<ArcaneButton action="base" customLabel={m.common_retry()} onclick={() => discovery.refetch()} />
			{:else if loadedBranch && loadedBranch === branch}
				<ArcaneTable
					contract="repository-import-candidates"
					{items}
					{columns}
					bind:selectedIds
					bind:requestOptions
					rowActions={RowActions}
					mobileCard={MobileCard}
					canSelectRow={canImportEntry}
					selectionDisabled={importing}
					withoutSearch
					withoutPagination
					allowMobileList
					listOnly
				>
					{#snippet emptyState()}
						<p>
							{{
								stack: m.git_repository_no_stacks,
								service: m.git_repository_no_services,
								compose: m.git_repository_no_projects
							}[kind]()}
						</p>
					{/snippet}
				</ArcaneTable>
			{/if}
		{/if}
	{/snippet}
</ResourcePageLayout>
