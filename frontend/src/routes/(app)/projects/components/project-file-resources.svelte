<script lang="ts">
	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { EmptyState } from '#lib/components/states/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { ConfigsIcon, SecretsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ProjectFileResource } from '#lib/types/project.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';

	let {
		kind,
		resources,
		canEdit = false,
		onOpenFile
	}: {
		kind: 'configs' | 'secrets';
		resources: ProjectFileResource[];
		canEdit?: boolean;
		onOpenFile: (path: string) => void;
	} = $props();

	type Row = ProjectFileResource & { id: string };
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });
	const icon = $derived(kind === 'configs' ? ConfigsIcon : SecretsIcon);
	const items = $derived({
		data: resources.map((item) => ({ ...item, id: item.name })),
		pagination: { currentPage: 1, totalPages: 1, totalItems: resources.length, itemsPerPage: resources.length }
	});
	const columns: ColumnSpec<Row>[] = [
		{ accessorKey: 'name', title: m.common_name(), cell: Name },
		{ accessorKey: 'uses', title: m.project_consuming_services(), cell: Consumers },
		{ id: 'mountPaths', title: m.project_mount_paths(), cell: Targets },
		{ accessorKey: 'path', title: m.project_backing_file(), cell: Backing }
	];

	function consumers(item: Row) {
		return [...new Set(item.uses.map(({ service }) => service))].join(', ') || '–';
	}
	function targets(item: Row) {
		return [...new Set(item.uses.map(({ target }) => target))].join(', ') || '–';
	}
	function backing(item: Row) {
		switch (item.status) {
			case 'available':
				return item.path ?? '–';
			case 'external':
				return m.project_external_input();
			case 'environment':
				return m.project_environment_input();
			case 'inline':
				return m.project_inline_input();
			case 'missing':
				return item.path ? `${item.path} · ${m.project_missing_input()}` : m.project_missing_input();
		}
	}
</script>

{#snippet Name({ item }: { item: Row })}
	<TableIdentityCell {icon} kind={kind === 'configs' ? 'config' : 'secret'}>
		{#if item.path && item.status === 'available'}
			<ResourceNameLink hitArea="cell" onclick={() => item.path && onOpenFile(item.path)}>{item.name}</ResourceNameLink>
		{:else}{item.name}{/if}
	</TableIdentityCell>
{/snippet}
{#snippet Consumers({ item }: { item: Row })}<span class="block max-w-64 truncate" title={consumers(item)}>{consumers(item)}</span
	>{/snippet}
{#snippet Targets({ item }: { item: Row })}<span class="block max-w-64 truncate" title={targets(item)}>{targets(item)}</span
	>{/snippet}
{#snippet Backing({ item }: { item: Row })}<span class="block max-w-64 truncate" title={backing(item)}>{backing(item)}</span
	>{/snippet}
{#snippet RowActions({ item }: { item: Row })}
	<RowActionsMenu name={item.name}>
		<DropdownMenu.Item disabled={!item.path || item.status !== 'available'} onclick={() => item.path && onOpenFile(item.path)}>
			{canEdit ? m.common_edit() : m.project_open_file()}
		</DropdownMenu.Item>
	</RowActionsMenu>
{/snippet}
{#snippet Mobile({ item }: { item: Row })}
	<UniversalMobileCard
		{item}
		icon={{ component: icon }}
		title={() => item.name}
		rowActions={RowActions}
		onclick={item.path && item.status === 'available' ? () => item.path && onOpenFile(item.path) : undefined}
		fields={[
			{ label: m.project_consuming_services(), getValue: consumers, icon },
			{ label: m.project_mount_paths(), getValue: targets, icon },
			{ label: m.project_backing_file(), getValue: backing, icon }
		]}
	/>
{/snippet}

<ArcaneTable
	contract="project-file-resources"
	{items}
	{columns}
	bind:requestOptions
	rowActions={RowActions}
	mobileCard={Mobile}
	withoutPagination
	withoutSearch
	selectionDisabled
	listOnly
>
	{#snippet emptyState()}
		<EmptyState
			{icon}
			title={kind === 'configs' ? m.swarm_configs_title() : m.swarm_secrets_title()}
			description={m.common_no_results_found()}
		/>
	{/snippet}
</ArcaneTable>
