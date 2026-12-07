<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import { StacksIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmStackListQuery, swarmStacksScope } from '#lib/query/swarm.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { createRefreshActionButtons } from '#lib/utils/resource-actions.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { repositoryImportHref, resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import SwarmStacksTable from './components/stacks-table.svelte';

	let { data } = $props();

	const pageState = new ResourceListPageState<SearchPaginationSortRequest>(untrack(() => data.requestOptions));
	const swarmQuery = createQuery(() => swarmEnvironmentsQueryOptions('swarm-stacks:list', { environmentId: data.environmentId }));
	const swarm = $derived(swarmQuery.data ?? data.swarm);

	const stacksScope = $derived(swarmStacksScope(swarm));
	const stacksQuery = createQuery(() => {
		const scope = stacksScope;
		return {
			...swarmStackListQuery(swarm, pageState.requestOptions),
			placeholderData: (previous, query) => (query?.queryKey[1] === scope ? previous : undefined),
			select: (value) => ({ envId: scope, value })
		};
	});
	const stacks = $derived(stacksQuery.data?.value ?? data.stacks);
	const isRefreshing = $derived(stacksQuery.isFetching && !stacksQuery.isPending);

	async function refresh() {
		await swarmQuery.refetch();
		await handleApiResultWithCallbacks({
			result: await tryCatch(stacksQuery.refetch({ throwOnError: true })),
			message: m.common_refresh_failed({ resource: m.swarm_stacks_title() })
		});
	}

	const totalStacks = $derived(stacks?.pagination?.totalItems ?? stacks?.data?.length ?? 0);

	const canCreateStack = $derived(swarm.managers.some((env) => hasPermission('swarm-stacks:create', env.id)));

	const actionButtons = $derived<ActionButton[]>([
		...createRefreshActionButtons({
			create: {
				allowed: canCreateStack,
				label: m.common_create_button({ resource: m.swarm_stack() }),
				onclick: () => goto(resourceDetailHref(resolve('/(app)/swarm/stacks/new')))
			},
			refreshLabel: m.common_refresh(),
			onRefresh: refresh,
			refreshing: isRefreshing
		}),
		...(canCreateStack && hasPermission('git-repositories:read', '')
			? [
					{
						id: 'import',
						action: 'pull' as const,
						label: m.swarm_stack_import_git(),
						onclick: () => goto(repositoryImportHref('stack', page.url.searchParams.get('env') ?? undefined))
					}
				]
			: [])
	]);

	const statCards: StatCardConfig[] = $derived([
		{
			title: m.swarm_stacks_total(),
			value: totalStacks,
			icon: StacksIcon,
			iconColor: 'text-info'
		}
	]);
</script>

<ResourcePageLayout title={m.swarm_stacks_title()} subtitle={m.swarm_stacks_subtitle()} {actionButtons} {statCards}>
	{#snippet mainContent()}
		<SwarmStacksTable
			{stacks}
			scope={stacksScope}
			bind:requestOptions={pageState.requestOptions}
			onRetry={() => stacksQuery.refetch()}
		/>
	{/snippet}
</ResourcePageLayout>
