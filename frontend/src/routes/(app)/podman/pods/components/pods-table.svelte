<script lang="ts">
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';

	import { actionConfigs } from '#lib/components/arcane-button/index.js';
	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import DetailLinksMenu from '#lib/components/arcane-table/detail-links-menu.svelte';
	import { environmentColumns } from '#lib/components/arcane-table/environment-column.js';
	import type { ColumnSpec, MobileFieldVisibility } from '#lib/components/arcane-table/index.js';
	import { UniversalMobileCard } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { CalendarIcon, ContainersIcon, TrashIcon, OverviewIcon, MetricsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { environmentStore } from '#lib/stores/environment.store.svelte.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { Pod } from '#lib/types/podman.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { PodmanPodAction } from '#lib/types/ui/podman.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import type { EnvironmentPage, EnvironmentRow } from '#lib/utils/environments.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import { podmanIdentityStatus, podmanStateVariant } from '#lib/utils/podman.js';

	import { confirmRemovePod, podActionLabels, podActionPermissions, runPodAction } from '../pod-actions';

	type PodRow = EnvironmentRow<Pod>;

	let {
		pods,
		requestOptions = $bindable(),
		onRetry
	}: {
		pods: EnvironmentPage<Paginated<Pod>>;
		requestOptions: SearchPaginationSortRequest;
		onRetry: () => Promise<unknown>;
	} = $props();

	const queryClient = useQueryClient();
	const scope = $derived(environmentStore.shownKey);

	async function invalidatePods() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.podman.podsPrefix(scope) });
	}

	const lifecycleActions: PodmanPodAction[] = ['start', 'stop', 'restart', 'pause', 'unpause', 'kill'];

	let mobileFieldVisibility = $state<Record<string, boolean>>({});

	const columns = $derived([
		...environmentColumns<PodRow>(),
		{ accessorKey: 'id', title: m.common_id(), hidden: true },
		{ accessorKey: 'name', title: m.common_name(), sortable: true, cell: NameCell },
		{ accessorKey: 'status', title: m.common_status(), sortable: true, cell: StatusCell },
		{ accessorKey: 'containers', title: m.containers(), cell: ContainersCell },
		{ accessorKey: 'networks', title: m.resource_networks_cap(), cell: NetworksCell },
		{ accessorKey: 'created', title: m.common_created(), sortable: true, cell: CreatedCell }
	] satisfies ColumnSpec<PodRow>[]);

	const mobileFields = [
		{ id: 'id', label: m.common_id(), defaultVisible: false },
		{ id: 'status', label: m.common_status(), defaultVisible: true },
		{ id: 'containers', label: m.containers(), defaultVisible: true },
		{ id: 'created', label: m.common_created(), defaultVisible: true }
	];
</script>

{#snippet NameCell({ item }: { item: PodRow })}
	<TableIdentityCell icon={ContainersIcon} status={podmanIdentityStatus(item.status)}>
		<ResourceNameLink
			hitArea="cell"
			class="font-medium hover:underline"
			href={resolve(`/(app)/podman/pods/[id]?env=${encodeURIComponent(item.environmentId)}`, { id: encodeURIComponent(item.id) })}
			>{item.name}</ResourceNameLink
		>
	</TableIdentityCell>
{/snippet}

{#snippet StatusCell({ item }: { item: PodRow })}
	<Badge variant={podmanStateVariant(item.status)} minWidth="20">{item.status}</Badge>
{/snippet}

{#snippet ContainersCell({ item }: { item: PodRow })}
	{item.containers?.length ?? 0}
{/snippet}

{#snippet NetworksCell({ item }: { item: PodRow })}
	{item.networks?.join(', ') || '-'}
{/snippet}

{#snippet CreatedCell({ item }: { item: PodRow })}
	{formatDateTimeShort(item.created)}
{/snippet}

{#snippet PodMobileCard({ item, mobileFieldVisibility }: { item: PodRow; mobileFieldVisibility: MobileFieldVisibility })}
	<UniversalMobileCard
		{item}
		icon={{ component: ContainersIcon, status: podmanIdentityStatus(item.status) }}
		title={(item: PodRow) => item.name}
		subtitle={(item: PodRow) => ((mobileFieldVisibility['id'] ?? false) ? item.id : null)}
		badges={(mobileFieldVisibility['status'] ?? true)
			? [(item: PodRow) => ({ variant: podmanStateVariant(item.status), text: item.status })]
			: []}
		fields={[
			{
				label: m.containers(),
				getValue: (item: PodRow) => String(item.containers?.length ?? 0),
				icon: ContainersIcon,
				iconVariant: 'gray' as const,
				show: mobileFieldVisibility['containers'] ?? true
			}
		]}
		footer={(mobileFieldVisibility['created'] ?? true)
			? {
					label: m.common_created(),
					getValue: (item: PodRow) => formatDateTimeShort(item.created),
					icon: CalendarIcon
				}
			: undefined}
		rowActions={RowActions}
		href={() =>
			resolve(`/(app)/podman/pods/[id]?env=${encodeURIComponent(item.environmentId)}`, { id: encodeURIComponent(item.id) })}
	/>
{/snippet}

{#snippet RowActions({ item }: { item: PodRow })}
	<RowActionsMenu name={item.name}>
		<DetailLinksMenu
			href={resolve(`/(app)/podman/pods/[id]?env=${encodeURIComponent(item.environmentId)}`, { id: encodeURIComponent(item.id) })}
			tabs={[
				{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
				{ value: 'containers', label: m.containers(), related: true, icon: ContainersIcon },
				{ value: 'network', label: m.resource_networks_cap(), related: true },
				{ value: 'resources', label: m.common_resources() },
				{ value: 'stats', label: m.containers_nav_metrics(), icon: MetricsIcon },
				{ value: 'processes', label: m.containers_processes_title() },
				{ value: 'inspect', label: m.common_inspect() }
			]}
		/>

		{@const allowedActions = lifecycleActions.filter((action) => hasPermission(podActionPermissions[action], item.environmentId))}
		{#if allowedActions.length > 0}
			<DropdownMenu.Separator />
			{#each allowedActions as action (action)}
				{@const Icon = actionConfigs[action].IconComponent}
				<DropdownMenu.Item onclick={() => runPodAction(item, action, invalidatePods)}>
					<Icon class="size-4" />{podActionLabels[action]()}
				</DropdownMenu.Item>
			{/each}
		{/if}
		{#if hasPermission('podman-pods:delete', item.environmentId)}
			<DropdownMenu.Separator />
			<DropdownMenu.Item variant="destructive" onclick={() => confirmRemovePod(item, invalidatePods)}>
				<TrashIcon class="size-4" />
				{m.common_remove()}
			</DropdownMenu.Item>
		{/if}
	</RowActionsMenu>
{/snippet}

<ArcaneTable
	contract="pods"
	persistKey="arcane-podman-pods-table"
	items={pods}
	bind:requestOptions
	bind:mobileFieldVisibility
	selectionDisabled={true}
	{onRetry}
	{columns}
	{mobileFields}
	rowActions={RowActions}
	mobileCard={PodMobileCard}
/>
