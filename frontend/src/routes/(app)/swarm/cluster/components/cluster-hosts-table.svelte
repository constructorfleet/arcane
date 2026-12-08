<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQueries } from '@tanstack/svelte-query';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { AgentIcon, NodesIcon, SettingsIcon, ViewDetailsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { environmentStore, type EnvironmentRef } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { isEnvironmentOnline } from '#lib/utils/docker.js';
	import { environmentHref } from '#lib/utils/environments.js';
	import { clusterJoinHref, resourceDetailHref } from '#lib/utils/resource-navigation.js';

	import { clusterNodesQuery } from '../cluster-nodes-query';
	import { hasConnectedAgent, type ClusterHost } from '../cluster-overview';

	let {
		rows,
		clusters,
		revision,
		loading
	}: {
		rows: ClusterHost[];
		clusters: Map<string, EnvironmentRef[]>;
		revision: number;
		loading: boolean;
	} = $props();

	const clusterManagers = $derived([...clusters.values()]);
	const nodeReaders = $derived(
		clusterManagers.flatMap(
			(managers) =>
				managers.find(
					(manager) => hasPermission('swarm-nodes:list', manager.id) && hasPermission('swarm-nodes:read', manager.id)
				) ?? []
		)
	);
	const joinManagers = $derived(
		clusterManagers.flatMap((managers) => managers.find((manager) => hasPermission('swarm:join', manager.id)) ?? [])
	);
	const nodes = createQueries(() => ({ queries: nodeReaders.map(({ id }) => clusterNodesQuery(id, revision)) }));
	const candidates = createQueries(() => ({
		queries: joinManagers.map(({ id }) => ({
			queryKey: queryKeys.swarm.joinCandidates(id, userStore.current),
			queryFn: () => swarmService.getSwarmJoinCandidates(id)
		}))
	}));

	const memberships = $derived.by(() => {
		const byHost = new Map<string, { nodeId: string; managerId: string }[]>();
		for (const [index, reader] of nodeReaders.entries()) {
			for (const node of nodes[index]?.data ?? []) {
				const agent = node.agent;
				if (!agent?.environmentId || agent.reportedNodeId !== node.id || !hasConnectedAgent(node)) continue;
				const matches = byHost.get(agent.environmentId) ?? [];
				matches.push({ nodeId: node.id, managerId: reader.id });
				byHost.set(agent.environmentId, matches);
			}
		}
		return byHost;
	});

	const items = $derived(
		rows
			.map(({ environment, status }) => {
				const runtime = environmentStore.available.find(({ id }) => id === environment.id);
				const online = !!runtime && isEnvironmentOnline(runtime);
				const membership = status?.clusterId ? 'manager' : status?.enabled ? 'worker' : online && status ? 'unjoined' : 'unknown';
				const matches = memberships.get(environment.id);
				const node = status?.enabled && online && matches?.length === 1 ? matches[0] : undefined;
				return {
					...environment,
					online,
					membership,
					href: node
						? resourceDetailHref(environmentHref(resolve('/(app)/swarm/nodes/[nodeId]', { nodeId: node.nodeId }), node.managerId))
						: undefined,
					joinVia:
						membership === 'unjoined'
							? joinManagers.filter((_, index) =>
									candidates[index]?.data?.some((entry) => entry.environmentId === environment.id)
								)
							: []
				} as const;
			})
			.sort((left, right) => left.name.localeCompare(right.name))
	);
	type HostRow = (typeof items)[number];
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: -1 } });

	function membershipBadge(item: HostRow) {
		switch (item.membership) {
			case 'manager':
				return { variant: 'purple', text: m.manager() } as const;
			case 'worker':
				return { variant: 'blue', text: m.worker() } as const;
			case 'unjoined':
				return { variant: 'gray', text: m.swarm_cluster_not_joined() } as const;
			default:
				return { variant: 'gray', text: m.common_unavailable() } as const;
		}
	}

	function connectionBadge(item: HostRow) {
		return item.online
			? ({ variant: 'green', text: m.environments_agent_status_connected() } as const)
			: ({ variant: 'gray', text: m.disconnected() } as const);
	}

	const columns = [
		{ accessorKey: 'name', title: m.host(), cell: NameCell },
		{ accessorKey: 'membership', title: m.swarm_cluster_membership(), cell: MembershipCell },
		{ accessorKey: 'online', title: m.swarm_node_agent_connection(), cell: ConnectionCell }
	] satisfies ColumnSpec<HostRow>[];
</script>

{#snippet NameCell({ item }: { item: HostRow })}
	<TableIdentityCell icon={AgentIcon} kind="host" status={item.online ? 'green' : 'red'}>
		{#if item.href}
			<ResourceNameLink href={item.href} hitArea="cell" class="w-full truncate">{item.name}</ResourceNameLink>
		{:else}
			<span class="truncate">{item.name}</span>
		{/if}
	</TableIdentityCell>
{/snippet}

{#snippet MembershipCell({ item }: { item: HostRow })}
	{@const { variant, text } = membershipBadge(item)}
	<Badge {variant}>{text}</Badge>
{/snippet}

{#snippet ConnectionCell({ item }: { item: HostRow })}
	{@const { variant, text } = connectionBadge(item)}
	<Badge {variant}>{text}</Badge>
{/snippet}

{#snippet HostCard({ item }: { item: HostRow })}
	<UniversalMobileCard
		{item}
		icon={() => ({ component: AgentIcon, status: item.online ? 'green' : 'red' })}
		title={(host: HostRow) => host.name}
		href={(host: HostRow) => host.href}
		badges={[membershipBadge, connectionBadge]}
		rowActions={Actions}
	/>
{/snippet}

{#snippet Actions({ item }: { item: HostRow })}
	<RowActionsMenu name={item.name}>
		<DropdownMenu.Item disabled={!item.href}>
			{#snippet child({ props })}
				<a {...props} href={item.href}><ViewDetailsIcon />{m.common_view_details()}</a>
			{/snippet}
		</DropdownMenu.Item>
		{#each item.joinVia as manager (manager.id)}
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a {...props} href={clusterJoinHref(manager.id, item.id)}>
						<NodesIcon /><span class="truncate">{m.swarm_cluster_join_via({ manager: manager.name })}</span>
					</a>
				{/snippet}
			</DropdownMenu.Item>
		{/each}
		{#if item.online && item.membership === 'manager' && joinManagers.some(({ id }) => id === item.id)}
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a {...props} href={clusterJoinHref(item.id)}>
						<NodesIcon />{m.swarm_easy_join_action()}
					</a>
				{/snippet}
			</DropdownMenu.Item>
		{/if}
		{#if item.online && item.membership !== 'unknown'}
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a {...props} href={environmentHref(resolve('/(app)/swarm/cluster/manage'), item.id)}>
						<SettingsIcon />{m.swarm_cluster_manage_host()}
					</a>
				{/snippet}
			</DropdownMenu.Item>
		{/if}
	</RowActionsMenu>
{/snippet}

<ArcaneTable
	contract="cluster-hosts"
	persistKey="hivemind-cluster-hosts"
	items={{
		data: items,
		pagination: {
			currentPage: 1,
			totalPages: 1,
			totalItems: items.length,
			grandTotalItems: items.length,
			itemsPerPage: items.length || 20,
			hasNextPage: false
		}
	}}
	bind:requestOptions
	{columns}
	{loading}
	listOnly
	withoutPagination
	withoutFilters
	withoutSearch
	selectionDisabled
	rowActions={Actions}
	mobileCard={HostCard}
/>
