<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { TabBar } from '#lib/components/tab-bar/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import { AgentIcon, AlertIcon, ApiKeyIcon, OverviewIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { EnvironmentRef } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { readableEnvironments, readEachEnvironment } from '#lib/utils/environments.js';

	import ClusterHostsTable from './components/cluster-hosts-table.svelte';
	import ClusterOverview from './components/cluster-overview.svelte';
	import ClusterSecretsKeys from './components/cluster-secrets-keys.svelte';

	const tabs = $derived([
		{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
		{ value: 'hosts', label: m.swarm_cluster_hosts(), icon: AgentIcon },
		...(userStore.isGlobalAdmin()
			? [{ value: 'secrets-keys' as const, label: m.swarm_cluster_secrets_keys(), icon: ApiKeyIcon }]
			: [])
	] as const);
	const urlTab = useUrlTab<'overview' | 'hosts' | 'secrets-keys'>({
		history: true,
		validTabs: () => tabs.map(({ value }) => value),
		defaultTab: () => 'overview'
	});

	const statusQuery = createQuery(() => {
		const environments = readableEnvironments('swarm:read');
		return {
			queryKey: [...queryKeys.swarm.status(environments.map((environment) => environment.id).join(',')), 'cluster-hosts'],
			queryFn: () =>
				readEachEnvironment(environments, (scope, config) => swarmService.getSwarmStatus(scope, config), {
					enabled: false
				})
		};
	});
	const rows = $derived(
		readableEnvironments('swarm:read').map((environment) => ({
			environment,
			status: statusQuery.data?.byEnvironment.find((entry) => entry.environment.id === environment.id)?.data
		}))
	);
	const failedEnvironments = $derived(statusQuery.data?.failedEnvironments ?? []);
	const clusters = $derived.by(() => {
		const byId = new Map<string, EnvironmentRef[]>();
		for (const { status, environment } of rows) {
			if (!status?.clusterId) continue;
			const managers = byId.get(status.clusterId) ?? [];
			managers.push(environment);
			byId.set(status.clusterId, managers);
		}
		return byId;
	});
	let revision = $state(0);

	async function refresh() {
		await statusQuery.refetch();
		revision += 1;
	}

	const actionButtons: ActionButton[] = $derived([
		...(readableEnvironments('environment-settings:read').length
			? [
					{
						id: 'host-storage',
						action: 'edit',
						label: m.host_storage_settings(),
						href: resolve('/(app)/swarm/cluster/hosts')
					} satisfies ActionButton
				]
			: []),
		{
			id: 'refresh',
			action: 'refresh',
			placement: 'secondary',
			iconOnly: true,
			label: m.common_refresh(),
			onclick: refresh,
			loading: statusQuery.isFetching,
			disabled: statusQuery.isFetching
		}
	]);
</script>

<ResourcePageLayout title={m.cluster()} subtitle={m.swarm_cluster_subtitle()} class="pb-6" {actionButtons}>
	{#snippet mainContent()}
		<div class="space-y-4 pb-6">
			{#if statusQuery.isError || failedEnvironments.length > 0}
				<Alert.Root variant="warning-subtle" size="sm" icon={AlertIcon}>
					<div class="flex flex-wrap items-center justify-between gap-2">
						<Alert.Description>
							{#if statusQuery.isError}
								{extractApiErrorMessage(statusQuery.error)}
							{:else}
								{m.all_environments_unavailable({
									environments: failedEnvironments
										.map(({ environment, message }) => `${environment.name} (${message})`)
										.join(', ')
								})}
							{/if}
						</Alert.Description>
						<ArcaneButton action="refresh" customLabel={m.common_retry()} onclick={refresh} />
					</div>
				</Alert.Root>
			{/if}

			<Tabs.Root value={urlTab.value} onValueChange={urlTab.select}>
				<TabBar items={[...tabs]} />
				<Tabs.Content value="overview">
					<div class="space-y-3">
						<div class="flex flex-wrap items-center justify-between gap-2">
							{#if readableEnvironments('swarm-nodes:list').length}
								<a href={resolve('/(app)/swarm/nodes')} class="text-sm font-medium text-primary hover:underline">{m.nodes()}</a>
							{/if}
						</div>
						{#each clusters as [clusterId, managers] (clusterId)}
							<ClusterOverview {clusterId} {managers} {revision} />
						{:else}
							<p class="text-sm text-muted-foreground">
								{statusQuery.isPending ? m.common_loading() : m.swarm_cluster_no_managers()}
							</p>
						{/each}
					</div>
				</Tabs.Content>
				<Tabs.Content value="hosts" layout="table">
					{#if urlTab.value === 'hosts'}
						<ClusterHostsTable {rows} {clusters} {revision} loading={statusQuery.isPending} />
					{/if}
				</Tabs.Content>
				{#if userStore.isGlobalAdmin()}
					<Tabs.Content value="secrets-keys">
						{#if urlTab.value === 'secrets-keys'}
							<div class="space-y-4">
								<p class="text-sm text-muted-foreground">{m.swarm_cluster_sops_description()}</p>
								{#each clusters as [clusterId, managers] (clusterId)}
									{#if managers[0]}
										<ClusterSecretsKeys {clusterId} environmentId={managers[0].id} />
									{/if}
								{:else}
									<p class="text-sm text-muted-foreground">
										{statusQuery.isPending ? m.common_loading() : m.swarm_cluster_no_managers()}
									</p>
								{/each}
							</div>
						{/if}
					</Tabs.Content>
				{/if}
			</Tabs.Root>
		</div>
	{/snippet}
</ResourcePageLayout>
