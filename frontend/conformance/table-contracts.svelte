<script lang="ts">
	import ArcaneTable from '../src/lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '../src/lib/components/arcane-table/index';
	import ResourceNameLink from '../src/lib/components/arcane-table/resource-name-link.svelte';
	import { tableContracts, type TableContractId } from '../src/lib/components/arcane-table/table-contracts';
	import TableIdentityCell from '../src/lib/components/arcane-table/table-identity-cell.svelte';
	import { LifecycleIndicator } from '../src/lib/components/lifecycle-indicator/index';
	import * as Table from '../src/lib/components/ui/table/index';
	import * as Tooltip from '../src/lib/components/ui/tooltip/index';
	import * as Icons from '../src/lib/icons/index';
	import type { IconType } from '../src/lib/icons/index';

	const params = new URLSearchParams(location.search);
	const contract = params.get('contract') as TableContractId;
	const schema = tableContracts[contract];
	const identity = schema.identity;
	let aliases: readonly string[] = [];
	if (identity) aliases = typeof identity.icon === 'string' ? [identity.icon] : identity.icon;
	const alias = params.get('icon') ?? aliases[0];
	const Icon = alias ? (Icons[alias as keyof typeof Icons] as IconType) : undefined;
	let selected = $state('');
	let siblingClicks = $state(0);
	const rows = [
		{ id: 'alpha', name: contract + ' alpha', value: 'First record' },
		{ id: 'beta', name: contract + ' beta', value: 'Second record' }
	];
	type Row = (typeof rows)[number];
	const items = { data: rows, pagination: { totalItems: 2, totalPages: 1, currentPage: 1, itemsPerPage: 10 } };
	const columns = [
		{ id: identity?.column ?? 'property', title: identity?.column ?? 'Property', accessorKey: 'name', cell: Name },
		{ accessorKey: 'value', title: 'Value' }
	] satisfies ColumnSpec<Row>[];
	const href = (row: Row) => (identity?.navigation === 'available-target' && row.id === 'alpha' ? '#alpha' : undefined);
</script>

{#snippet content(row: Row)}
	{#if href(row)}
		<ResourceNameLink href={href(row)!} hitArea="cell">{row.name}</ResourceNameLink>
	{:else if identity?.navigation === 'action'}
		<ResourceNameLink onclick={() => (selected = row.id)} hitArea="cell">{row.name}</ResourceNameLink>
	{:else}
		<span>{row.name}</span>
	{/if}
{/snippet}

{#snippet Name({ item }: { item: Row })}
	{#if Icon && identity}
		<TableIdentityCell icon={Icon} kind={identity.resource}>{@render content(item)}</TableIdentityCell>
		{#if params.has('siblings')}<span data-testid={'hint-' + item.id}><LifecycleIndicator scriptPath="/qa/pre-deploy.sh" /></span
			><button aria-label={'Sibling action ' + item.id} onclick={() => siblingClicks++}>Sibling action</button>{/if}
	{:else}
		<span>{item.name}</span>
	{/if}
{/snippet}

{#snippet mobile({ item }: { item: Row })}
	{#if Icon}<UniversalMobileCard
			{item}
			title={(row) => row.name}
			{href}
			icon={{ component: Icon, variant: 'gray' }}
			fields={[{ label: 'Value', getValue: (row: Row) => row.value }]}
		>
			{#snippet titleContent(row: Row)}
				{#if identity?.navigation === 'action'}<ResourceNameLink onclick={() => (selected = row.id)}>{row.name}</ResourceNameLink
					>{:else}{row.name}{/if}
			{/snippet}
		</UniversalMobileCard>{/if}
{/snippet}

<Tooltip.Provider>
	<main class="min-h-screen bg-background p-4 text-foreground">
		<h1>{contract} shared schema fixture</h1>
		<p>Representative schema data; this fixture does not render the owning page.</p>
		{#if identity}
			<ArcaneTable {contract} {items} {columns} selectionDisabled withoutFilters mobileCard={mobile} />
		{:else}
			<Table.Root {contract}
				><Table.Header><Table.Row><Table.Head>Property</Table.Head><Table.Head>Value</Table.Head></Table.Row></Table.Header
				><Table.Body
					>{#each rows as row}<Table.Row variant="static"
							><Table.Cell>{row.name}</Table.Cell><Table.Cell>{row.value}</Table.Cell></Table.Row
						>{/each}</Table.Body
				></Table.Root
			>
		{/if}
		<p data-testid="sibling-count">Sibling clicks {siblingClicks}</p>
		{#if selected}<p role="status">Selected {selected}</p>{/if}
	</main>
</Tooltip.Provider>
