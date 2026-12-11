<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import DetailLinksMenu from '#lib/components/arcane-table/detail-links-menu.svelte';
	import { environmentColumns } from '#lib/components/arcane-table/environment-column.js';
	import type { ColumnSpec, MobileFieldVisibility } from '#lib/components/arcane-table/index.js';
	import { UniversalMobileCard } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell, { type IdentityStatus } from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import IfPermitted from '#lib/components/if-permitted.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import {
		StacksIcon,
		EditIcon,
		ServicesIcon,
		TrashIcon,
		StopIcon,
		PlayIcon,
		ConfigurationIcon,
		NetworksIcon,
		VolumesIcon,
		TasksIcon,
		ConfigsIcon,
		SecretsIcon,
		OverviewIcon,
		CalendarIcon,
		UpdateIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SwarmStackSummary } from '#lib/types/swarm.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { SwarmStacksPaginatedResponse } from '#lib/types/ui/swarm.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { environmentHref, type EnvironmentPage, type EnvironmentRow } from '#lib/utils/environments.js';
	import { formatOptionalDateTime, formatRelativeTime } from '#lib/utils/formatting.js';
	import { resourceTableHref } from '#lib/utils/resource-navigation.js';
	import { confirmUpdateSwarmImages } from '#lib/utils/swarm-image-actions.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import { bringDownStack, bringUpStack, canPruneStackFiles, confirmPruneStackFiles } from '../stack-actions.js';

	let {
		stacks,
		scope,
		requestOptions = $bindable(),
		onRetry
	}: {
		stacks: StackPage;
		scope: string;
		requestOptions: SearchPaginationSortRequest;
		onRetry: () => Promise<unknown>;
	} = $props();

	const queryClient = useQueryClient();

	type StackRow = EnvironmentRow<SwarmStackSummary>;
	type StackPage = EnvironmentPage<SwarmStacksPaginatedResponse>;

	let isLoading = $state(false);

	function stackHref(stack: StackRow, tab?: string) {
		const path = resolve('/(app)/swarm/stacks/[name]', { name: encodeURIComponent(stack.name) });
		return resourceTableHref(
			environmentHref(path + (tab ? `?tab=${tab}` : ''), stack.environmentId),
			requestOptions.pagination?.page
		);
	}

	function handleDelete(stack: StackRow) {
		openConfirmDialog({
			title: m.common_delete_title({ resource: m.swarm_stack() }),
			message: m.common_delete_confirm({ resource: m.swarm_stack() }),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: async () => {
					isLoading = true;
					await handleApiResultWithCallbacks({
						result: await tryCatch(swarmService.removeStack(stack.name, stack.environmentId)),
						message: m.common_delete_failed({ resource: `${m.swarm_stack()} "${stack.name}"` }),
						setLoadingState: (v) => (isLoading = v),
						onSuccess: async () => {
							toast.success(m.common_delete_success({ resource: `${m.swarm_stack()} "${stack.name}"` }));
							await queryClient.invalidateQueries({ queryKey: queryKeys.swarm.listPrefix(scope, 'stacks') });
						}
					});
				}
			}
		});
	}

	function stackActionOptions(stack: StackRow) {
		return {
			name: stack.name,
			environmentId: stack.environmentId,
			setLoading: (loading: boolean) => (isLoading = loading),
			onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.swarm.listPrefix(scope, 'stacks') })
		};
	}

	const columns = [
		{ accessorKey: 'id', title: m.common_id(), hidden: true },
		...environmentColumns<StackRow>(),
		{ accessorKey: 'name', title: m.common_name(), sortable: true, cell: NameCell },
		{ accessorKey: 'services', title: m.services(), sortable: true, cell: ServicesCell },
		{ id: 'tasks', title: m.tasks(), cell: TasksCell },
		{ id: 'source', title: m.source(), cell: SourceCell },
		{ accessorKey: 'createdAt', title: m.common_created(), sortable: true, cell: CreatedCell, hidden: true },
		{ accessorKey: 'updatedAt', title: m.deployment_last_updated(), sortable: true, cell: UpdatedCell }
	] satisfies ColumnSpec<StackRow>[];

	const mobileFields = [
		{ id: 'services', label: m.services(), defaultVisible: true },
		{ id: 'source', label: m.source(), defaultVisible: true },
		{ id: 'tasks', label: m.tasks(), defaultVisible: true },
		{ id: 'createdAt', label: m.common_created(), defaultVisible: false },
		{ id: 'updatedAt', label: m.deployment_last_updated(), defaultVisible: true }
	];

	let mobileFieldVisibility = $state<Record<string, boolean>>({});
	function stackIdentityStatus(item: StackRow): IdentityStatus | undefined {
		if (item.runningTasks == null || item.desiredTasks == null) return undefined;
		if (item.desiredTasks === 0) return 'gray';
		return item.runningTasks >= item.desiredTasks ? 'green' : 'red';
	}
</script>

{#snippet NameCell({ item }: { item: StackRow })}
	<ResourceNameLink href={stackHref(item)} hitArea="cell">
		<TableIdentityCell icon={StacksIcon} kind="stack" status={stackIdentityStatus(item)}>
			{item.name}
		</TableIdentityCell></ResourceNameLink
	>
{/snippet}

{#snippet ServicesCell({ item }: { item: StackRow })}<ResourceNameLink
		hitArea="cell"
		href={stackHref(item, 'services')}
		class="text-primary-text hover:underline">{item.services}</ResourceNameLink
	>{/snippet}
{#snippet TasksCell({ item }: { item: StackRow })}<ResourceNameLink
		hitArea="cell"
		href={stackHref(item, 'tasks')}
		class="font-mono {item.desiredTasks && item.runningTasks != null && item.runningTasks >= item.desiredTasks
			? 'text-success'
			: ''} {item.desiredTasks && item.runningTasks != null && item.runningTasks < item.desiredTasks ? 'text-destructive' : ''}"
		>{item.runningTasks ?? m.unavailable()} / {item.desiredTasks ?? m.unavailable()}</ResourceNameLink
	>{/snippet}
{#snippet SourceCell({ item }: { item: StackRow })}{item.hasSource
		? m.deployment_saved_stack()
		: m.deployment_discovered()}{/snippet}

{#snippet CreatedCell({ value }: { value: unknown })}
	<span class="text-sm">{formatRelativeTime(String(value ?? '')) || m.common_unknown()}</span>
{/snippet}

{#snippet UpdatedCell({ value }: { value: unknown })}
	<span class="text-sm">{formatOptionalDateTime(String(value ?? ''))}</span>
{/snippet}

{#snippet StackMobileCardSnippet({
	item,
	mobileFieldVisibility
}: {
	item: StackRow;
	mobileFieldVisibility: MobileFieldVisibility;
})}
	<UniversalMobileCard
		{item}
		icon={() => ({
			component: StacksIcon,
			status: stackIdentityStatus(item)
		})}
		title={(item: StackRow) => item.name}
		href={stackHref}
		subtitle={(item: StackRow) =>
			(mobileFieldVisibility['createdAt'] ?? false) ? formatRelativeTime(item.createdAt) || m.common_unknown() : null}
		fields={[
			{
				label: m.services(),
				getValue: (item: StackRow) => String(item.services),
				icon: ServicesIcon,
				iconVariant: 'gray' as const,
				show: mobileFieldVisibility['services'] ?? true
			},
			{
				label: m.tasks(),
				type: 'component',
				getValue: (item: StackRow) => ({ item }),
				component: TasksCell,
				show: mobileFieldVisibility['tasks'] ?? true
			},
			{
				label: m.source(),
				getValue: (item: StackRow) => (item.hasSource ? m.deployment_saved_stack() : m.deployment_discovered()),
				icon: ConfigurationIcon,
				iconVariant: 'gray' as const,
				show: mobileFieldVisibility['source'] ?? true
			},
			{
				label: m.deployment_last_updated(),
				getValue: (item: StackRow) => formatOptionalDateTime(item.updatedAt),
				icon: CalendarIcon,
				iconVariant: 'gray' as const,
				show: mobileFieldVisibility['updatedAt'] ?? true
			}
		]}
		rowActions={RowActions}
	/>
{/snippet}

{#snippet RowActions({ item }: { item: StackRow })}
	<RowActionsMenu name={item.name}>
		<DetailLinksMenu
			href={stackHref(item)}
			tabs={[
				{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
				{
					value: 'compose',
					label: m.deploy(),
					icon: ConfigurationIcon,
					visible: hasPermission('swarm-stacks:read', item.environmentId)
				},
				{ value: 'services', label: m.services(), icon: ServicesIcon, related: true, visible: item.services > 0 },
				{ value: 'tasks', label: m.tasks(), icon: TasksIcon, related: true, visible: item.services > 0 },
				{
					value: 'networks',
					label: m.resource_networks_cap(),
					icon: NetworksIcon,
					related: true,
					visible: hasPermission('networks:list', item.environmentId)
				},
				{
					value: 'volumes',
					label: m.resource_volumes_cap(),
					icon: VolumesIcon,
					related: true,
					visible: hasPermission('volumes:list', item.environmentId)
				},
				{
					value: 'secrets',
					label: m.swarm_secrets_title(),
					icon: SecretsIcon,
					related: true,
					visible: hasPermission('swarm-secrets:list', item.environmentId)
				},
				{
					value: 'configs',
					label: m.swarm_configs_title(),
					icon: ConfigsIcon,
					related: true,
					visible: hasPermission('swarm-configs:list', item.environmentId)
				}
			]}
		/>
		{#if !item.hasSource && hasPermission('swarm-stacks:create', item.environmentId)}
			<DropdownMenu.Item
				onclick={() =>
					goto(
						resourceTableHref(
							resolve(
								`/(app)/swarm/stacks/new?adoptStack=${encodeURIComponent(item.name)}&env=${encodeURIComponent(item.environmentId)}`
							),
							requestOptions.pagination?.page
						)
					)}
			>
				<EditIcon class="size-4" />
				{m.onboard_stack()}
			</DropdownMenu.Item>
		{/if}
		<IfPermitted perm="swarm-stacks:update" envId={item.environmentId}>
			<DropdownMenu.Separator />
			{#if item.hasSource}
				<DropdownMenu.Item
					onclick={() =>
						goto(
							resourceTableHref(
								resolve(
									`/(app)/swarm/stacks/new?fromStack=${encodeURIComponent(item.name)}&env=${encodeURIComponent(item.environmentId)}`
								),
								requestOptions.pagination?.page
							)
						)}><EditIcon />{m.edit_stack()}</DropdownMenu.Item
				>
			{/if}
			{#if item.hasSource && item.services > 0}
				<DropdownMenu.Item onclick={() => bringDownStack(stackActionOptions(item))} disabled={isLoading}>
					<StopIcon class="size-4" />
					{m.common_down()}
				</DropdownMenu.Item>
			{/if}
			{#if item.hasSource}
				<DropdownMenu.Item onclick={() => bringUpStack(stackActionOptions(item))} disabled={isLoading}>
					<PlayIcon class="size-4" />
					{m.deploy_saved_source()}
				</DropdownMenu.Item>
			{/if}
			{#if item.hasSource && item.services > 0}
				<DropdownMenu.Item
					disabled={isLoading}
					onclick={() => {
						const { environmentId, setLoading, onSuccess } = stackActionOptions(item);
						confirmUpdateSwarmImages({ target: { kind: 'stack', name: item.name }, environmentId, setLoading, onSuccess });
					}}
				>
					<UpdateIcon class="size-4" />{m.compose_pull_redeploy()}
				</DropdownMenu.Item>
			{/if}
		</IfPermitted>
		{#if item.hasSource && canPruneStackFiles(item.environmentId)}
			<DropdownMenu.Item onclick={() => confirmPruneStackFiles(stackActionOptions(item))} disabled={isLoading}>
				<TrashIcon class="size-4" />{m.swarm_stack_prune_file_versions()}
			</DropdownMenu.Item>
		{/if}
		<IfPermitted perm="swarm-stacks:delete" envId={item.environmentId}>
			<DropdownMenu.Separator />
			<DropdownMenu.Item variant="destructive" onclick={() => handleDelete(item)} disabled={isLoading}>
				<TrashIcon class="size-4" />
				{m.common_delete()}
			</DropdownMenu.Item>
		</IfPermitted>
	</RowActionsMenu>
{/snippet}

<ArcaneTable
	contract="stacks"
	persistKey="arcane-swarm-stacks-table"
	items={stacks}
	bind:requestOptions
	bind:mobileFieldVisibility
	selectionDisabled={true}
	{onRetry}
	{columns}
	{mobileFields}
	rowActions={RowActions}
	mobileCard={StackMobileCardSnippet}
/>
