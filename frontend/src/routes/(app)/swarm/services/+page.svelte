<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { ServicesIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmServiceListQuery } from '#lib/query/swarm.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { createRefreshActionButtons } from '#lib/utils/resource-actions.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import SwarmServicesTable from './components/services-table.svelte';

	let { data } = $props();

	const pageState = new ResourceListPageState<SearchPaginationSortRequest>(untrack(() => data.requestOptions));
	const swarmQuery = createQuery(() => swarmEnvironmentsQueryOptions('swarm-services:list'));
	const swarm = $derived(swarmQuery.data ?? data.swarm);

	const servicesQuery = createQuery(() => {
		const scope = swarm.scope;
		return {
			...swarmServiceListQuery(swarm, pageState.requestOptions),
			placeholderData: (previous, query) => (query?.queryKey[1] === scope ? previous : undefined),
			select: (value) => ({ envId: scope, value })
		};
	});
	const services = $derived(servicesQuery.data?.value ?? data.services);
	const isRefreshing = $derived(servicesQuery.isFetching && !servicesQuery.isPending);

	async function refresh() {
		await swarmQuery.refetch();
		await handleApiResultWithCallbacks({
			result: await tryCatch(servicesQuery.refetch({ throwOnError: true })),
			message: m.common_refresh_failed({ resource: m.services() })
		});
	}

	const totalServices = $derived(services?.pagination?.totalItems ?? services?.data?.length ?? 0);

	const canCreateService = $derived(
		swarm.managers.some((env) => hasPermission('swarm-stacks:create', env.id) && hasPermission('swarm-services:create', env.id))
	);
	let sourcesOpen = $state(false);
	const sourceManagers = $derived(
		swarm.managers.filter(({ id }) => hasPermission('swarm-stacks:read', id) && hasPermission('swarm-services:read', id))
	);
	const sourceList = createQuery(() => ({
		queryKey: ['independent-service-sources', sourceManagers.map(({ id }) => id)],
		enabled: sourcesOpen,
		queryFn: () =>
			Promise.all(sourceManagers.map(async (env) => ({ env, names: await swarmService.listIndependentSources(env.id) })))
	}));

	const actionButtons = $derived.by(() => {
		const actions = createRefreshActionButtons({
			create: {
				allowed: canCreateService,
				label: m.common_create_button({ resource: m.swarm_service() }),
				onclick: () => goto(resourceDetailHref(resolve('/(app)/swarm/services/source')))
			},
			refreshLabel: m.common_refresh(),
			onRefresh: refresh,
			refreshing: isRefreshing
		});
		if (sourceManagers.length) {
			actions.push({
				id: 'saved-sources',
				action: 'edit',
				label: m.swarm_saved_service_sources(),
				onclick: () => (sourcesOpen = true)
			});
		}
		return actions;
	});

	const statCards: StatCardConfig[] = $derived([
		{
			title: m.swarm_services_total(),
			value: totalServices,
			icon: ServicesIcon,
			iconColor: 'text-info'
		}
	]);
</script>

<ResourcePageLayout title={m.services()} subtitle={m.swarm_services_subtitle()} {actionButtons} {statCards}>
	{#snippet mainContent()}
		<SwarmServicesTable
			{services}
			invalidateKey={queryKeys.swarm.listPrefix(swarm.scope, 'services')}
			bind:requestOptions={pageState.requestOptions}
			onRetry={() => servicesQuery.refetch()}
		/>
	{/snippet}
</ResourcePageLayout>

<Dialog.Root bind:open={sourcesOpen}>
	<Dialog.Content>
		<Dialog.Header><Dialog.Title>{m.swarm_saved_service_sources()}</Dialog.Title></Dialog.Header>
		{#if sourceList.isError}
			<p role="alert">{m.common_load_failed({ resource: m.swarm_saved_service_sources() })}</p>
		{:else if sourceList.isPending}
			<p>{m.common_loading()}</p>
		{:else if !sourceList.data?.some(({ names }) => names.length)}
			<p>{m.common_no_results_found()}</p>
		{:else}
			<ul class="max-h-72 space-y-2 overflow-auto">
				{#each sourceList.data ?? [] as { env, names } (env.id)}
					{#each names as name (name)}
						{@const query = new URLSearchParams({ env: env.id, fromStack: name, serviceSource: '1' })}
						<li>
							<a
								class="text-primary-text hover:underline"
								href={resourceDetailHref(resolve(`/(app)/swarm/services/source?${query}`))}>{name}</a
							>
						</li>
					{/each}
				{/each}
			</ul>
		{/if}
	</Dialog.Content>
</Dialog.Root>
