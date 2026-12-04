<script lang="ts">
	import { goto } from '$app/navigation';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import SwarmKvFormDialog from '#lib/components/dialogs/swarm-kv-form-dialog.svelte';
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
	import { destinationEnvironmentId, type EnvironmentPage, type EnvironmentRow } from '#lib/utils/environments.js';
	import { createRefreshActionButtons } from '#lib/utils/resource-actions.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { swarmKvFileEditHref, type SwarmKvResource } from '#lib/utils/swarm-kv.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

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
	let isDialogOpen = $state(false);
	let dialogSession = $state(0);
	let editEnvironmentId = $state('');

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

	function openCreateDialog(environmentId: string) {
		editEnvironmentId = environmentId;
		dialogSession += 1;
		isDialogOpen = true;
	}

	async function openEditor(item: EnvironmentRow<SwarmKvSummary>, detailUrl: string) {
		if (!hasPermission(resource.permissions.read, item.environmentId)) return;
		const href = await swarmKvFileEditHref(resource.kind, item, item.environmentId);
		await goto(href ? resourceDetailHref(href) : detailUrl);
	}

	async function handleSaved() {
		isDialogOpen = false;
		await queryClient.invalidateQueries({ queryKey: queryKeys.swarm.listPrefix(swarm.scope, resource.kind) });
	}

	const actionButtons = $derived(
		createRefreshActionButtons({
			create: {
				allowed: swarm.managers.some((env) => hasPermission(resource.permissions.create, env.id)),
				label: resource.createLabel(),
				onclick: () => openCreateDialog(destinationEnvironmentId(editEnvironmentId, resource.permissions.create, swarm.managers))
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

<ResourcePageLayout title={resource.title()} subtitle={resource.subtitle()} {actionButtons} {statCards}>
	{#snippet mainContent()}
		<SwarmKvTable
			{resource}
			{items}
			scope={swarm.scope}
			bind:requestOptions={pageState.requestOptions}
			onRetry={() => itemsQuery.refetch()}
			onEdit={openEditor}
		/>
	{/snippet}

	{#snippet additionalContent()}
		{#if dialogSession > 0}
			{#key dialogSession}
				<SwarmKvFormDialog
					bind:open={isDialogOpen}
					{resource}
					bind:environmentId={editEnvironmentId}
					environments={swarm.managers}
					onSaved={handleSaved}
				/>
			{/key}
		{/if}
	{/snippet}
</ResourcePageLayout>
