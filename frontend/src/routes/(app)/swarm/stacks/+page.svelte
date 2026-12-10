<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import { StacksIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmStackListQuery, swarmStacksScope } from '#lib/query/swarm.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { createComposeResourceAction } from '#lib/utils/resource-actions.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';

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

	const totalStacks = $derived(stacks?.pagination?.totalItems ?? stacks?.data?.length ?? 0);

	const canCreateStack = $derived(swarm.managers.some((env) => hasPermission('swarm-stacks:create', env.id)));

	const actionButtons: ActionButton[] = $derived(
		canCreateStack
			? [
					createComposeResourceAction(
						'stack',
						hasPermission('git-repositories:read', ''),
						page.url.searchParams.get('env') ?? undefined
					)
				]
			: []
	);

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
