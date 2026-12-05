<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ArrowLeftIcon, GitBranchIcon, SearchIcon, StacksIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { useRepositoryUses } from '#lib/query/repository-uses.svelte.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { readableEnvironments } from '#lib/utils/environments.js';
	import { previousResourcePath, resourceDetailHref } from '#lib/utils/resource-navigation.js';

	const id = $derived(page.params.id ?? '');
	let { data }: import('./$types').PageProps = $props();
	const managerQuery = createQuery(() => swarmEnvironmentsQueryOptions('swarm-stacks:create'));
	const environments = $derived(managerQuery.data?.managers ?? []);
	let target = $state(untrack(() => page.url.searchParams.get('env') ?? ''));
	const env = $derived(environments.some(({ id }) => id === target) ? target : (environments[0]?.id ?? ''));
	let chosenBranch = $state(untrack(() => page.url.searchParams.get('branch') ?? ''));
	const branch = $derived(chosenBranch || data.branches.find(({ isDefault }) => isDefault)?.name || data.branches[0]?.name || '');
	type StackEntry = {
		id: string;
		path: string;
		name: string;
		status?: 'saved' | 'failed';
		error?: string;
		savedEnv?: string;
		needsSopsKey?: boolean;
	};

	let loadedBranch = $state('');
	let entries = $state<StackEntry[]>([]);
	let selectedIds = $state<string[]>([]);
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: -1 } });
	const items = $derived({
		data: loadedBranch === branch ? entries : [],
		pagination: { currentPage: 1, totalPages: 1, totalItems: entries.length, itemsPerPage: entries.length }
	});
	const columns = [
		{ accessorKey: 'path', title: m.git_stack_compose_path(), cell: ComposePath },
		{ accessorKey: 'name', title: m.swarm_stack_import_stack_name(), cell: StackName }
	] satisfies ColumnSpec<StackEntry>[];

	let revision = $state<string>();
	let scanning = $state(false);
	let importing = $state(false);
	let error = $state('');
	const storage = createQuery(() => ({
		queryKey: ['managed-storage', env],
		queryFn: () => swarmService.getManagedStorage(env),
		enabled: !!env && readableEnvironments('swarm-stacks:read').some(({ id }) => id === env)
	}));
	const selected = $derived(entries.filter((entry) => selectedIds.includes(entry.id) && entry.status !== 'saved'));
	const used = $derived(new Set(storage.data?.stacks ?? []));
	const badNames = $derived.by(() => {
		const counts = new Map<string, number>();
		for (const entry of entries) {
			if (entry.status !== 'saved') counts.set(entry.name, (counts.get(entry.name) ?? 0) + 1);
		}
		return new Set(
			entries
				.filter(
					({ name, status }) =>
						status !== 'saved' && (!/^[a-z0-9][a-z0-9_-]{0,127}$/.test(name) || used.has(name) || (counts.get(name) ?? 0) > 1)
				)
				.map(({ id }) => id)
		);
	});
	const eligible = $derived(entries.filter((entry) => entry.status !== 'saved' && !badNames.has(entry.id)));
	const repositoryUses = useRepositoryUses();
	const isDatastore = $derived(repositoryUses.storageRepositoryIds.has(id));
	const isBackup = $derived(repositoryUses.backupRepositoryIds.has(id));
	const canOnboard = $derived(
		!!env &&
			!repositoryUses.pending &&
			data.repository?.enabled === true &&
			(data.repository.uses?.includes('import') ?? (!isDatastore && !isBackup))
	);
	const ready = $derived(
		canOnboard &&
			!!loadedBranch &&
			loadedBranch === branch &&
			!scanning &&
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
											entries = entries.map(({ id, path, name }) => ({ id, path, name }));
										}
									}))
								}
							]
						: []),
					{
						id: 'scan',
						action: 'base',
						label: m.find_compose_files(),
						icon: SearchIcon,
						placement: 'primary',
						disabled: !branch || importing,
						loading: scanning,
						onclick: scan,
						menuItems: data.branches.map(({ name }) => ({
							id: name,
							label: name,
							icon: GitBranchIcon,
							disabled: name === branch,
							onclick: () => {
								chosenBranch = name;
								selectedIds = [];
							}
						}))
					},
					{
						id: 'onboard',
						action: 'save',
						label: m.git_stack_onboard_action(),
						placement: 'primary',
						disabled: !ready || !eligible.length,
						loading: importing,
						menuItems: [
							{
								id: 'selected',
								label: m.git_stack_onboard_selected(),
								disabled: !selected.length || selected.some(({ id }) => badNames.has(id)),
								onclick: () => saveEntries(selected)
							},
							{
								id: 'all',
								label: m.git_stack_onboard_all(),
								onclick: confirmAll
							}
						]
					}
				]
			: roleActions
	);

	async function scan() {
		if (!canOnboard || !branch || importing || scanning) return;
		scanning = true;
		error = '';
		entries = [];
		selectedIds = [];
		loadedBranch = '';
		try {
			const result = await gitRepositoryService.browseFiles(id, branch, undefined, true);
			entries = result.files.map(({ path }) => {
				const segments = path.split('/');
				const basename = segments.pop() ?? '';
				if (segments.at(-1) === 'compose') segments.pop();
				const name = (segments.at(-1) || basename.replace(/\.ya?ml$/, ''))
					.toLowerCase()
					.replace(/[^a-z0-9_-]+/g, '-')
					.replace(/^[^a-z0-9]+/, '');
				return { id: path, path, name };
			});
			loadedBranch = branch;
			revision = result.revision;
		} catch (cause) {
			error = extractApiErrorMessage(cause);
		} finally {
			scanning = false;
		}
	}

	async function saveEntries(list: StackEntry[]) {
		if (!ready || !list.length || list.some(({ id, status }) => badNames.has(id) || status === 'saved')) return;
		importing = true;
		try {
			for (const entry of list) {
				try {
					const saved = await swarmService.importStackSource(env, {
						repositoryId: id,
						branch,
						composePath: entry.path,
						stackName: entry.name,
						revision
					});
					entry.status = 'saved';
					entry.needsSopsKey = saved.files?.some((file) => file.needsSopsKey);
					entry.savedEnv = env;
					selectedIds = selectedIds.filter((id) => id !== entry.id);
				} catch (cause) {
					entry.status = 'failed';
					entry.error = extractApiErrorMessage(cause);
				}
			}
			if (storage.isEnabled) await storage.refetch();
		} finally {
			importing = false;
		}
	}

	function confirmAll() {
		const list = eligible;
		openConfirmDialog({
			title: m.git_stack_onboard_all(),
			message: m.git_stack_onboard_confirm({ count: list.length }),
			confirm: { label: m.git_stack_onboard_all(), action: () => saveEntries(list) }
		});
	}

	function savedPath(entry: StackEntry) {
		return resourceDetailHref(
			`${resolve('/(app)/swarm/stacks/[name]', { name: entry.name })}?env=${encodeURIComponent(entry.savedEnv ?? env)}&tab=compose`
		);
	}
</script>

{#snippet ComposePath({ item }: { item: StackEntry })}
	<TableIdentityCell icon={StacksIcon}>
		<span class="break-all">{item.path}</span>
	</TableIdentityCell>
{/snippet}

{#snippet StackName({ item }: { item: StackEntry })}
	{#if item.status === 'saved'}
		<a class="text-primary hover:underline" href={savedPath(item)}>{m.imported_stack()} · {item.name}</a>
		{#if item.needsSopsKey}<p class="text-sm text-muted-foreground">{m.swarm_secret_needs_sops_key()}</p>{/if}
	{:else}
		<Input aria-label={m.swarm_stack_import_stack_name()} bind:value={item.name} disabled={importing} />
		{#if badNames.has(item.id)}<p class="text-sm text-destructive">{m.stack_name_conflict()}</p>{/if}
		{#if item.status === 'failed'}<p role="alert" class="text-sm text-destructive">{item.error}</p>{/if}
	{/if}
{/snippet}

{#snippet RowActions({ item }: { item: StackEntry })}
	<RowActionsMenu name={item.path}>
		{#if item.status === 'saved'}
			<DropdownMenu.Item onclick={() => goto(savedPath(item))}>{m.common_view_details()}</DropdownMenu.Item>
		{:else}
			<DropdownMenu.Item disabled={!ready || badNames.has(item.id)} onclick={() => saveEntries([item])}>
				{m.git_stack_onboard_action()}
			</DropdownMenu.Item>
		{/if}
	</RowActionsMenu>
{/snippet}

{#snippet MobileCard({ item }: { item: StackEntry })}
	<UniversalMobileCard {item} icon={{ component: StacksIcon }} title={() => item.path} rowActions={RowActions}>
		{@render StackName({ item })}
	</UniversalMobileCard>
{/snippet}

<ResourcePageLayout
	title={data.repository ? m.git_repository_stacks_title({ repository: data.repository.name }) : m.browse_stacks()}
	subtitle={canOnboard ? branch || undefined : undefined}
	{actionButtons}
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
		{#if data.loadError && !isDatastore && !isBackup}<p role="alert">{data.loadError}</p>{/if}
		{#if error}<p role="alert">{error}</p>{/if}
		{#if canOnboard}
			<ArcaneTable
				contract="repository-stack-candidates"
				{items}
				{columns}
				bind:selectedIds
				bind:requestOptions
				rowActions={RowActions}
				mobileCard={MobileCard}
				selectAll={false}
				selectionDisabled={importing}
				withoutSearch
				withoutPagination
				allowMobileList
				listOnly
			>
				{#snippet emptyState()}
					<p>{loadedBranch === branch && branch ? m.no_compose_files_found() : m.choose_branch_to_find_stacks()}</p>
				{/snippet}
			</ArcaneTable>
		{/if}
	{/snippet}
</ResourcePageLayout>
