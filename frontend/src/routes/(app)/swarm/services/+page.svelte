<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import { ServicesIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmServiceListQuery } from '#lib/query/swarm.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { createRefreshActionButtons } from '#lib/utils/resource-actions.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { repositoryImportHref, resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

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
	const actionButtons = $derived<ActionButton[]>([
		...createRefreshActionButtons({
			create: {
				allowed: canCreateService,
				label: m.common_create_button({ resource: m.swarm_service() }),
				onclick: () => goto(resourceDetailHref(resolve('/(app)/swarm/services/source')))
			},
			refreshLabel: m.common_refresh(),
			onRefresh: refresh,
			refreshing: isRefreshing
		}),
		...(canCreateService && hasPermission('git-repositories:read', '')
			? [
					{
						id: 'import',
						action: 'pull' as const,
						label: m.swarm_stack_import_git(),
						onclick: () => goto(repositoryImportHref('service', page.url.searchParams.get('env') ?? undefined))
					}
				]
			: [])
	]);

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
