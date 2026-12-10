<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { ContainersIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerListQuery } from '#lib/query/containers.js';
	import type { ContainerStatusCounts } from '#lib/types/container.js';
	import { ENVIRONMENT_FILTER, environmentFilterIds, environmentName, readableEnvironments } from '#lib/utils/environments.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';

	import ContainerEnvironmentSync from './components/container-environment-sync.svelte';
	import ContainerTable from './components/container-table.svelte';

	let { data } = $props();

	const pageState = new ResourceListPageState(
		untrack(() => data.containerRequestOptions),
		() => data.linkedAgent,
		() => data.containerRequestOptions
	);
	let groupByProject = $state(false);
	let hasSeenEnvironmentSync = $state(false);

	const countsFallback: ContainerStatusCounts = {
		runningContainers: 0,
		stoppedContainers: 0,
		totalContainers: 0,
		unhealthyContainers: 0,
		updatesAvailable: 0
	};

	const containersQuery = createQuery(() => {
		const scope = pageState.scope;
		const options = { ...pageState.requestOptions, groupByProject };
		return {
			...containerListQuery(scope, readableEnvironments('containers:list', data.linkedAgent), options),
			placeholderData: (previous, query) => {
				if (query?.queryKey[1] !== scope || !previous) return undefined;
				const picked = environmentFilterIds(options.filters?.[ENVIRONMENT_FILTER]);
				if (picked.length === 0 || previous.data.every((row) => picked.includes(row.environmentId))) return previous;
				return { ...previous, data: [], groups: [] };
			},
			select: (value) => ({ envId: scope, value })
		};
	});

	const containers = $derived(containersQuery.data?.value ?? data.containers);
	const resourcesReady = $derived(containersQuery.data?.envId === pageState.scope);

	function handleEnvironmentChange() {
		if (!hasSeenEnvironmentSync) {
			hasSeenEnvironmentSync = true;
			return;
		}

		pageState.requestOptions = {
			...pageState.requestOptions,
			pagination: {
				page: 1,
				limit: pageState.requestOptions.pagination?.limit ?? containers.pagination?.itemsPerPage ?? 20
			}
		};
	}

	const containerStatusCounts = $derived(resourcesReady ? (containers.counts ?? countsFallback) : countsFallback);

	const actionButtons: ActionButton[] = $derived(
		data.linkedAgent
			? [{ id: 'all-agents', action: 'base', placement: 'secondary', label: m.all_nodes(), href: resolve('/(app)/containers') }]
			: []
	);

	const statCards: StatCardConfig[] = $derived([
		{
			title: m.common_total(),
			value: containerStatusCounts.totalContainers,
			icon: ContainersIcon,
			iconColor: 'text-info'
		},
		{
			title: m.common_running(),
			value: containerStatusCounts.runningContainers,
			icon: ContainersIcon,
			iconColor: 'text-success'
		},
		{
			title: m.common_stopped(),
			value: containerStatusCounts.stoppedContainers,
			icon: ContainersIcon,
			iconColor: 'text-destructive'
		}
	]);
</script>

{#key pageState.scope}
	<ContainerEnvironmentSync onActivate={handleEnvironmentChange} />
{/key}

<ResourcePageLayout
	title={m.containers()}
	subtitle={data.linkedAgent ? m.agent_resource_list_scope({ name: environmentName(data.linkedAgent) }) : m.containers_subtitle()}
	{actionButtons}
	{statCards}
>
	{#snippet mainContent()}
		{#if resourcesReady}
			{#key data.linkedAgent}
				<ContainerTable
					showEnvironment={!data.linkedAgent}
					linkedAgent={data.linkedAgent}
					scope={pageState.scope}
					{containers}
					bind:requestOptions={pageState.requestOptions}
					bind:groupByProject
					loading={containersQuery.isPlaceholderData}
					onRetry={() => containersQuery.refetch()}
					refreshError={containersQuery.error}
				/>
			{/key}
		{/if}
	{/snippet}
</ResourcePageLayout>
