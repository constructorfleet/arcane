<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { mode } from 'mode-watcher';
	import type { Snippet } from 'svelte';
	import { toast } from 'svelte-sonner';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import ActionMenuItem from '#lib/components/arcane-table/cells/action-menu-item.svelte';
	import DetailLinksMenu from '#lib/components/arcane-table/detail-links-menu.svelte';
	import { environmentColumns } from '#lib/components/arcane-table/environment-column.js';
	import type { ColumnSpec, MobileFieldVisibility } from '#lib/components/arcane-table/index.js';
	import { UniversalMobileCard } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import * as ArcaneTooltip from '#lib/components/arcane-tooltip/index.js';
	import ProjectUpdateItem from '#lib/components/project-update-item.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import {
		AlertIcon,
		ContainersIcon,
		NetworksIcon,
		VolumesIcon,
		ConfigsIcon,
		SecretsIcon,
		ServicesIcon,
		FolderOpenIcon,
		CalendarIcon,
		ProjectsIcon,
		OverviewIcon,
		LogsIcon,
		ConfigurationIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { projectService } from '#lib/services/project-service.js';
	import { environmentStore } from '#lib/stores/environment.store.svelte.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { Project, ProjectTagOption } from '#lib/types/project.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { getStatusVariant, getThemedIconUrl } from '#lib/utils/docker.js';
	import {
		getProjectUpdateStatus,
		getProjectUpdateText,
		getProjectUpdateTooltip,
		getProjectUpdateVariant
	} from '#lib/utils/docker.js';
	import { type EnvironmentPage, type EnvironmentRow, rowKey } from '#lib/utils/environments.js';
	import { capitalizeFirstLetter, formatOptionalDateTime, formatRelativeTime } from '#lib/utils/formatting.js';
	import { projectContainerCounts } from '#lib/utils/project-container-counts.js';
	import { resourceTableHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { summarizeUpdateCheckResult } from '#lib/utils/update-actions.js';
	import { projectOnboardHref } from '#lib/utils/workload-source.js';

	import { createProjectActions, projectLifecycleActions } from '../projects-table.actions';
	import { getProjectIdentityStatus, type ActionStatus } from '../projects-table.helpers';

	type ProjectRow = EnvironmentRow<Project>;

	let {
		projects,
		requestOptions = $bindable(),
		withoutFilters = false,
		showArchived = false,
		onToggleArchived,
		onRetry,
		refreshError,
		availableTags = [],
		emptyState
	}: {
		projects: EnvironmentPage<Paginated<Project>>;
		requestOptions: SearchPaginationSortRequest;
		withoutFilters?: boolean;
		showArchived?: boolean;
		onToggleArchived?: (checked: boolean) => void | Promise<void>;
		onRetry: () => Promise<unknown>;
		refreshError?: unknown;
		availableTags?: ProjectTagOption[];
		emptyState?: Snippet;
	} = $props();

	const actionStatus = $state<Record<string, ActionStatus>>({});
	let checkingProjectIds = $state<Record<string, boolean>>({});
	let tagCatalog = $derived(availableTags);

	const queryClient = useQueryClient();

	async function refreshProjects() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(environmentStore.shownKey) });
	}

	async function handleCheckProjectUpdates(project: ProjectRow) {
		if (project.isDiscovered || checkingProjectIds[rowKey(project)]) {
			return;
		}

		checkingProjectIds = {
			...checkingProjectIds,
			[rowKey(project)]: true
		};

		try {
			const operationResult = await tryCatch(
				(async () => {
					const result = await projectService.checkUpdates(project.id, project.environmentId);
					summarizeUpdateCheckResult(result);
					await refreshProjects();
				})()
			);
			if (operationResult.error !== null) {
				toast.error(m.containers_check_updates_failed());
			}
		} finally {
			checkingProjectIds = {
				...checkingProjectIds,
				[rowKey(project)]: false
			};
		}
	}

	function getConfigurationErrorMessage(project: Project): string | undefined {
		const configurationError = project.configurationError;
		if (!configurationError) return undefined;
		const params = { path: configurationError.path, uid: configurationError.uid, gid: configurationError.gid };
		return configurationError.blocksOperations ? m.env_file_unreadable_blocked(params) : m.env_file_unreadable_ignored(params);
	}

	function getStatusTooltip(project: Project): string | undefined {
		const configurationMessage = getConfigurationErrorMessage(project);
		if (configurationMessage) return configurationMessage;
		return project.status.toLowerCase() === 'unknown' && project.statusReason ? project.statusReason : undefined;
	}

	let mobileFieldVisibility = $state<Record<string, boolean>>({});
	const projectActions = createProjectActions({ refreshProjects, actionStatus });
	const showProjectsRoot = $derived(
		new Set((projects?.data ?? []).flatMap((project) => (project.projectsRoot ? [project.projectsRoot] : []))).size > 1
	);
	const columns = $derived.by(
		() =>
			[
				...environmentColumns<ProjectRow>(),
				{ accessorKey: 'id', title: m.common_id(), hidden: true },
				{ accessorKey: 'name', title: m.common_name(), sortable: true, cell: NameCell },
				{
					id: 'tags',
					hidden: true,
					accessorFn: (row) => row.tags?.map((tag) => tag.name) ?? [],
					title: m.common_tags(),
					cell: TagsCell,
					filterOptions: tagCatalog.map((tag) => ({ label: tag.name, value: tag.name }))
				},
				{ hidden: true, accessorKey: 'path', title: m.common_working_directory(), sortable: true, cell: DirectoryCell },
				{ accessorKey: 'status', title: m.common_status(), sortable: true, cell: StatusCell },
				{
					id: 'updates',
					accessorFn: (row) => getProjectUpdateStatus(row.updateInfo),
					title: m.updates(),
					sortable: false,
					cell: UpdatesCell
				},
				{ hidden: true, accessorKey: 'createdAt', title: m.common_created(), sortable: true, cell: CreatedCell },
				{ accessorKey: 'serviceCount', title: m.services(), sortable: true },
				{ id: 'containers', title: m.containers(), cell: ContainersCell },
				{ id: 'source', title: m.source(), cell: SourceCell },
				{ accessorKey: 'updatedAt', title: m.deployment_last_updated(), sortable: true, cell: UpdatedCell }
			] satisfies ColumnSpec<ProjectRow>[]
	);

	const mobileFields = [
		{ id: 'id', label: m.common_id(), defaultVisible: false },
		{ id: 'directory', label: m.common_working_directory(), defaultVisible: false },
		{ id: 'status', label: m.common_status(), defaultVisible: true },
		{ id: 'tags', label: m.common_tags(), defaultVisible: false },
		{ id: 'updates', label: m.updates(), defaultVisible: true },
		{ id: 'serviceCount', label: m.services(), defaultVisible: true },
		{ id: 'containers', label: m.containers(), defaultVisible: true },
		{ id: 'source', label: m.source(), defaultVisible: true },
		{ id: 'updatedAt', label: m.deployment_last_updated(), defaultVisible: true },
		{ id: 'createdAt', label: m.common_created(), defaultVisible: false }
	];
</script>

{#snippet NameCell({ item }: { item: ProjectRow })}
	<TableIdentityCell
		icon={ProjectsIcon}
		kind="project"
		imageUrl={getThemedIconUrl(item, mode.current)}
		imageAlt={item.name}
		status={getProjectIdentityStatus(item.status)}
	>
		<ResourceNameLink
			class="min-w-0 flex-1 truncate"
			href={resourceTableHref(
				resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(item.environmentId)}&tab=overview`, { projectId: item.id }),
				requestOptions.pagination?.page
			)}>{item.name}</ResourceNameLink
		>
		{#if item.isArchived}
			<span class="rounded-xl bg-muted px-1.5 py-0.5 text-xs font-medium text-muted-foreground"
				>{m.projects_archived_badge()}</span
			>
		{/if}
	</TableIdentityCell>
{/snippet}

{#snippet TagsCell({ item }: { item: ProjectRow })}
	<div class="flex max-w-64 flex-wrap gap-1">
		{#each (item.tags ?? []).slice(0, 3) as tag (tag.name)}<Badge variant="outline">{tag.name}</Badge
			>{/each}{#if (item.tags?.length ?? 0) > 3}<Badge variant="outline">+{item.tags!.length - 3}</Badge>{/if}
	</div>
{/snippet}

{#snippet DirectoryCell({ item }: { item: ProjectRow })}
	<span class="block max-w-88 truncate text-muted-foreground" title={item.path}>
		{#if showProjectsRoot && item.projectsRoot && item.relativePath}
			<span class="text-muted-foreground/60">{item.projectsRoot}/</span>{item.relativePath}
		{:else if showProjectsRoot && item.projectsRoot}
			{item.path}
		{:else}
			{item.relativePath || item.dirName || item.path}
		{/if}
	</span>
{/snippet}

{#snippet ContainersCell({ item }: { item: ProjectRow })}
	{@const counts = projectContainerCounts(item)}
	{#if counts}
		<span class={counts.tone}>{counts.text}</span>
	{:else}—{/if}
{/snippet}

{#snippet SourceCell({ item }: { item: ProjectRow })}
	{item.isDiscovered ? m.deployment_discovered() : m.deployment_saved_project()}
{/snippet}

{#snippet UpdatedCell({ item }: { item: ProjectRow })}
	{formatOptionalDateTime(item.updatedAt)}
{/snippet}

{#snippet StatusCell({ item }: { item: ProjectRow })}
	{@const statusTooltip = getStatusTooltip(item)}
	{#if actionStatus[rowKey(item)] === 'redeploying'}
		<Badge variant="primary" minWidth="20" beam>{m.common_action_redeploying()}</Badge>
	{:else if statusTooltip}
		<ArcaneTooltip.Root>
			<ArcaneTooltip.Trigger>
				<span class="inline-flex items-center gap-1.5">
					<Badge variant={getStatusVariant(item.status)} minWidth="20">{capitalizeFirstLetter(item.status)}</Badge>
					{#if item.configurationError}
						<AlertIcon class="size-4 text-warning" aria-label={m.env_file_unreadable_title()} />
					{/if}
				</span>
			</ArcaneTooltip.Trigger>
			<ArcaneTooltip.Content>
				<p class="max-w-xs text-xs">{statusTooltip}</p>
			</ArcaneTooltip.Content>
		</ArcaneTooltip.Root>
	{:else}
		<span class="inline-flex flex-wrap items-center gap-1.5">
			<Badge variant={getStatusVariant(item.status)} minWidth="20">{capitalizeFirstLetter(item.status)}</Badge>
		</span>
	{/if}
{/snippet}

{#snippet UpdatesCell({ item }: { item: ProjectRow })}
	<ProjectUpdateItem
		updateInfo={item.updateInfo}
		environmentId={item.environmentId}
		onCheck={() => handleCheckProjectUpdates(item)}
		checking={!!checkingProjectIds[rowKey(item)]}
		disabled={!!item.isDiscovered || !!item.isArchived || !!item.configurationError?.blocksOperations}
		class="mr-2"
	/>
{/snippet}

{#snippet CreatedCell({ value }: { value: unknown })}
	{#if value}{formatRelativeTime(String(value))}{/if}
{/snippet}

{#snippet ProjectMobileCardSnippet({
	item,
	mobileFieldVisibility
}: {
	item: ProjectRow;
	mobileFieldVisibility: MobileFieldVisibility;
})}
	<UniversalMobileCard
		{item}
		icon={(item: ProjectRow) => ({
			component: ProjectsIcon,
			status: getProjectIdentityStatus(item.status),
			imageUrl: getThemedIconUrl(item, mode.current) ?? undefined,
			alt: item.name
		})}
		title={(item: ProjectRow) => item.name}
		subtitle={(item: ProjectRow) => ((mobileFieldVisibility['id'] ?? false) ? item.id : null)}
		badges={[
			(item: ProjectRow) =>
				(mobileFieldVisibility['status'] ?? true)
					? {
							variant: getStatusVariant(item.status),
							text: capitalizeFirstLetter(item.status),
							tooltip: getStatusTooltip(item)
						}
					: null,
			(item: ProjectRow) =>
				item.isArchived
					? {
							variant: 'gray' as const,
							text: m.projects_archived_badge()
						}
					: null,
			(item: ProjectRow) =>
				(mobileFieldVisibility['updates'] ?? true)
					? {
							variant: getProjectUpdateVariant(item.updateInfo),
							text: getProjectUpdateText(item.updateInfo),
							tooltip: getProjectUpdateTooltip(item.updateInfo)
						}
					: null
		]}
		fields={[
			{
				label: m.common_tags(),
				type: 'component',
				getValue: (item: ProjectRow) => ({ item }),
				component: TagsCell,
				show: mobileFieldVisibility['tags'] ?? false
			},
			{
				label: m.common_working_directory(),
				getValue: (item: ProjectRow) =>
					showProjectsRoot && item.projectsRoot ? item.path : item.relativePath || item.dirName || item.path,
				icon: FolderOpenIcon,
				iconVariant: 'gray' as const,
				show: mobileFieldVisibility['directory'] ?? false
			},
			{
				label: m.services(),
				getValue: (item: ProjectRow) => {
					const serviceCount = item.serviceCount ? Number(item.serviceCount) : (item.services?.length ?? 0);
					return `${serviceCount} ${Number(serviceCount) === 1 ? 'service' : 'services'}`;
				},
				icon: ServicesIcon,
				iconVariant: 'gray' as const,
				show: mobileFieldVisibility['serviceCount'] ?? true
			},
			{
				label: m.containers(),
				type: 'component',
				getValue: (item: ProjectRow) => ({ item }),
				component: ContainersCell,
				show: mobileFieldVisibility['containers'] ?? true
			},
			{
				label: m.source(),
				type: 'component',
				getValue: (item: ProjectRow) => ({ item }),
				component: SourceCell,
				show: mobileFieldVisibility['source'] ?? true
			},
			{
				label: m.deployment_last_updated(),
				type: 'component',
				getValue: (item: ProjectRow) => ({ item }),
				component: UpdatedCell,
				show: mobileFieldVisibility['updatedAt'] ?? true
			}
		]}
		footer={(mobileFieldVisibility['createdAt'] ?? false) && item.createdAt
			? {
					label: m.common_created(),
					getValue: (item: ProjectRow) => formatRelativeTime(item.createdAt),
					icon: CalendarIcon
				}
			: undefined}
		rowActions={RowActions}
		href={() =>
			resourceTableHref(
				resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(item.environmentId)}&tab=overview`, { projectId: item.id }),
				requestOptions.pagination?.page
			)}
	/>
{/snippet}

{#snippet RowActions({ item }: { item: ProjectRow })}
	{@const status = actionStatus[rowKey(item)]}
	{@const envId = item.environmentId}
	<RowActionsMenu name={item.name}>
		<DetailLinksMenu
			href={resourceTableHref(
				resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(envId)}&tab=overview`, { projectId: item.id }),
				requestOptions.pagination?.page
			)}
			tabs={[
				{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
				{
					value: 'containers',
					label: m.containers(),
					icon: ContainersIcon,
					related: true,
					visible: hasPermission('containers:list', envId)
				},
				{
					value: 'networks',
					label: m.resource_networks_cap(),
					icon: NetworksIcon,
					related: true,
					visible: hasPermission('containers:list', envId) && hasPermission('networks:list', envId)
				},
				{
					value: 'volumes',
					label: m.resource_volumes_cap(),
					icon: VolumesIcon,
					related: true,
					visible: hasPermission('containers:list', envId) && hasPermission('volumes:list', envId)
				},
				{ value: 'configs', label: m.swarm_configs_title(), icon: ConfigsIcon, related: true, visible: !item.isDiscovered },
				{ value: 'secrets', label: m.swarm_secrets_title(), icon: SecretsIcon, related: true, visible: !item.isDiscovered },
				{ value: 'deploy', label: m.deploy(), icon: ConfigurationIcon },
				{
					value: 'logs',
					label: m.common_logs(),
					icon: LogsIcon,
					visible: !item.isDiscovered && hasPermission('projects:logs', envId)
				}
			]}
		/>

		{#if item.isDiscovered}
			{@const onboardHref = projectOnboardHref(item, envId)}
			{#if onboardHref}
				<DropdownMenu.Separator />
				<DropdownMenu.Item onclick={() => goto(resourceTableHref(onboardHref, requestOptions.pagination?.page))}>
					<ConfigurationIcon class="size-4" />{m.onboard_project()}
				</DropdownMenu.Item>
			{/if}
		{:else}
			<DropdownMenu.Separator />

			{#if !item.isArchived && hasPermission('projects:update', envId)}
				<DropdownMenu.Item
					onclick={() =>
						goto(
							resourceTableHref(
								resolve(`/(app)/projects/[projectId]/edit?env=${encodeURIComponent(envId)}`, { projectId: item.id }),
								requestOptions.pagination?.page
							)
						)}
				>
					<ConfigurationIcon class="size-4" />{m.edit_project()}
				</DropdownMenu.Item>
			{/if}
			{#each projectLifecycleActions(item, envId, status ?? '', projectActions, item.configurationError?.blocksOperations ? m.env_file_unreadable_title() : undefined) as action (action.id)}
				<ActionMenuItem
					onclick={action.onclick}
					disabled={action.disabled}
					title={action.disabledReason}
					icon={action.icon}
					label={action.label}
					loading={action.loading}
					destructive={action.destructive}
				/>
			{/each}
		{/if}
	</RowActionsMenu>
{/snippet}

{#snippet ArchivedToolbarAction()}
	<div
		class="flex min-h-9 w-full items-center gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5 py-1.5 md:w-auto md:border-0 md:bg-transparent md:px-1 md:py-0"
	>
		<Switch
			id="projects-show-archived"
			checked={showArchived}
			onCheckedChange={(checked) => {
				void onToggleArchived?.(checked === true);
			}}
		/>
		<Label for="projects-show-archived" variant="muted" class="mb-0 min-w-0">
			{m.projects_show_archived()}
		</Label>
	</div>
{/snippet}

<ArcaneTable
	contract="projects"
	{emptyState}
	persistKey="arcane-project-table"
	items={projects}
	bind:requestOptions
	bind:mobileFieldVisibility
	selectionDisabled={true}
	{withoutFilters}
	{onRetry}
	{refreshError}
	{columns}
	{mobileFields}
	customToolbarActions={ArchivedToolbarAction}
	rowActions={RowActions}
	mobileCard={ProjectMobileCardSnippet}
/>
