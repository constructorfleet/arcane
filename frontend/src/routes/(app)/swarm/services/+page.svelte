<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import { ServicesIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmServiceListQuery } from '#lib/query/swarm.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';

	import SwarmServicesTable from './components/services-table.svelte';

	let { data } = $props();

	const pageState = new ResourceListPageState<SearchPaginationSortRequest>(untrack(() => data.requestOptions));
	const swarmQuery = createQuery(() =>
		swarmEnvironmentsQueryOptions('swarm-services:list', { environmentId: data.environmentId })
	);
	const swarm = $derived(swarmQuery.data ?? data.swarm);

	const servicesQuery = createQuery(() => {
		const scope = swarm.scope;
		return {
			...swarmServiceListQuery(swarm, pageState.requestOptions, { includeSaved: true }),
			placeholderData: (previous, query) => (query?.queryKey[1] === scope ? previous : undefined),
			select: (value) => ({ envId: scope, value })
		};
	});
	const services = $derived(servicesQuery.data?.value ?? data.services);

	const totalServices = $derived(services?.pagination?.totalItems ?? services?.data?.length ?? 0);

	const statCards: StatCardConfig[] = $derived([
		{
			title: m.swarm_services_total(),
			value: totalServices,
			icon: ServicesIcon,
			iconColor: 'text-info'
		}
	]);
</script>

<ResourcePageLayout title={m.services()} subtitle={m.swarm_services_subtitle()} {statCards}>
	{#snippet mainContent()}
		<SwarmServicesTable
			{services}
			invalidateKey={queryKeys.swarm.listPrefix(swarm.scope, 'services')}
			bind:requestOptions={pageState.requestOptions}
			onRetry={() => servicesQuery.refetch()}
		/>
	{/snippet}
</ResourcePageLayout>
