<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { swarmEnvironmentsQueryOptions, type SwarmEnvironments } from '#lib/components/swarm/swarm-environments.js';
	import { ResourcePageLayout, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmKvListQuery } from '#lib/query/swarm.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { SwarmKvSummary } from '#lib/types/ui/swarm.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { destinationEnvironmentId, type EnvironmentPage } from '#lib/utils/environments.js';
	import { createRefreshActionButtons } from '#lib/utils/resource-actions.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import type { SwarmKvResource } from '#lib/utils/swarm-kv.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import SwarmKvCreate from './swarm-kv-create.svelte';
	import SwarmKvTable from './swarm-kv-table.svelte';

	let {
		resource,
		initialSwarm,
		initialItems,
		initialRequestOptions
	}: {
		resource: SwarmKvResource;
		initialSwarm: SwarmEnvironments;
		initialItems: EnvironmentPage<Paginated<SwarmKvSummary>>;
		initialRequestOptions: SearchPaginationSortRequest;
	} = $props();

	const queryClient = useQueryClient();
	const swarmQuery = createQuery(() => swarmEnvironmentsQueryOptions(resource.permissions.list));
	const swarm = $derived(swarmQuery.data ?? initialSwarm);

	const pageState = new ResourceListPageState<SearchPaginationSortRequest>(untrack(() => initialRequestOptions));
	const creating = $derived(page.url.searchParams.get('create') === '1');
	let editEnvironmentId = $state('');
	const backUrl = $derived.by(() => {
		const url = new URL(page.url.href);
		url.searchParams.delete('create');
		return url.pathname + url.search;
	});
	const createAllowed = $derived(swarm.managers.some((env) => hasPermission(resource.permissions.create, env.id)));
	$effect(() => {
		if (creating && !editEnvironmentId) {
			editEnvironmentId = destinationEnvironmentId(
				page.url.searchParams.get('env') ?? '',
				resource.permissions.create,
				swarm.managers
			);
		}
	});

	const itemsQuery = createQuery(() => {
		const scope = swarm.scope;
		return {
			...swarmKvListQuery(swarm, resource.kind, pageState.requestOptions),
			placeholderData: (previous, query) => (query?.queryKey[1] === scope ? previous : undefined),
			select: (value) => ({ envId: scope, value })
		};
	});
	const items = $derived(itemsQuery.data?.value ?? initialItems);
	const refreshing = $derived(itemsQuery.isFetching && !itemsQuery.isPending);

	async function refresh() {
		await swarmQuery.refetch();
		await handleApiResultWithCallbacks({
			result: await tryCatch(itemsQuery.refetch({ throwOnError: true })),
			message: m.common_refresh_failed({ resource: resource.title() })
		});
	}

	function openCreate() {
		const url = new URL(page.url.href);
		url.searchParams.set('create', '1');
		void goto(url);
	}

	async function handleSaved() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.swarm.listPrefix(swarm.scope, resource.kind) });
		await goto(backUrl);
	}

	const actionButtons = $derived(
		createRefreshActionButtons({
			create: {
				allowed: createAllowed,
				label: resource.createLabel(),
				onclick: openCreate
			},
			refreshLabel: m.common_refresh(),
			onRefresh: refresh,
			refreshing
		})
	);

	const statCards: StatCardConfig[] = $derived([
		{
			title: resource.title(),
			value: items.pagination?.totalItems ?? items.data.length,
			icon: resource.icon,
			iconColor: 'text-info'
		}
	]);
</script>

{#if creating && createAllowed}
	<SwarmKvCreate
		{backUrl}
		{resource}
		bind:environmentId={editEnvironmentId}
		environments={swarm.managers}
		onSaved={handleSaved}
	/>
{:else}
	<ResourcePageLayout title={resource.title()} subtitle={resource.subtitle()} {actionButtons} {statCards}>
		{#snippet mainContent()}
			<SwarmKvTable
				{resource}
				{items}
				scope={swarm.scope}
				bind:requestOptions={pageState.requestOptions}
				onRetry={() => itemsQuery.refetch()}
			/>
		{/snippet}
	</ResourcePageLayout>
{/if}
