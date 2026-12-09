<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ActionButtonGroup } from '#lib/components/action-button-group/index.js';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { KeyValueCard } from '#lib/components/resource-detail/index.js';
	import ResourceHeaderIdentity from '#lib/components/resource-detail/resource-header-identity.svelte';
	import SourceDocument from '#lib/components/resource-detail/source-document.svelte';
	import StackDeploymentCard from '#lib/components/swarm/stack-deployment-card.svelte';
	import StackSharedInputs from '#lib/components/swarm/stack-shared-inputs.svelte';
	import SwarmKvScopedPanel from '#lib/components/swarm/swarm-kv-scoped-panel.svelte';
	import { type TabItem } from '#lib/components/tab-bar/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import {
		ServicesIcon,
		TasksIcon,
		StacksIcon,
		TrashIcon,
		EditIcon,
		StopIcon,
		PlayIcon,
		UpdateIcon,
		NetworksIcon,
		VolumesIcon,
		ConfigsIcon,
		ConfigurationIcon,
		SecretsIcon,
		OverviewIcon
	} from '#lib/icons/index.js';
	import type { ActionButton } from '#lib/layouts/index.js';
	import TabbedPageLayout from '#lib/layouts/tabbed-page-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmStackQuery, swarmStackServiceListQuery, swarmStackTaskListQuery } from '#lib/query/swarm.js';
	import { APIError } from '#lib/services/api-service.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { formatOptionalDateTime, formatRelativeTime } from '#lib/utils/formatting.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { confirmUpdateSwarmImages } from '#lib/utils/swarm-image-actions.js';
	import { declaredExternalResources } from '#lib/utils/swarm-resource-relations.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import SwarmServicesTable from '../../services/components/services-table.svelte';
	import SwarmTasksTable from '../../tasks/components/tasks-table.svelte';
	import StackRelatedResources from '../components/stack-related-resources.svelte';
	import { bringDownStack, bringUpStack } from '../stack-actions.js';

	let { data } = $props();

	let servicesRequestOptions = $state(untrack(() => data.servicesRequestOptions));
	let tasksRequestOptions = $state(untrack(() => data.tasksRequestOptions));

	const stackQuery = createQuery(() => ({
		...swarmStackQuery(data.envId, data.stackName),
		placeholderData: (previous, query) => (query?.queryKey[1] === data.envId ? previous : undefined)
	}));
	const stack = $derived(stackQuery.data ?? data.stack);

	type StackTab = 'overview' | 'compose' | 'services' | 'tasks' | 'networks' | 'volumes' | 'secrets' | 'configs' | 'inputs';
	const isLoading = $state({ refresh: false, remove: false, down: false, up: false, updateImages: false });
	const isMutating = $derived(isLoading.remove || isLoading.down || isLoading.up || isLoading.updateImages);

	const stackName = $derived(stack?.name ?? data.stackName);
	const hasLiveStack = $derived((stack?.services ?? 0) > 0);
	const envId = $derived(data.envId);
	const canReadStackSource = $derived(hasPermission('swarm-stacks:read', envId));
	const savedSource = createQuery(() => ({
		queryKey: ['swarm', envId, 'saved-stack-source', data.stackName] as const,
		queryFn: ({ queryKey: [, environmentId, , name] }) =>
			swarmService.getStackSource(name, environmentId, undefined, { timeout: 30_000 }),
		enabled: canReadStackSource,
		retry: false
	}));
	const source = $derived(savedSource.data ?? null);
	const sourceState = $derived.by(() => {
		if (!canReadStackSource) return 'forbidden';
		if (source) return 'available';
		if (savedSource.isPending) return 'loading';
		const failure = savedSource.error;
		if (failure instanceof APIError && failure.status === 404) return 'missing';
		if (failure instanceof APIError && failure.status === 403) return 'forbidden';
		return 'error';
	});
	const canViewSource = $derived(canReadStackSource && sourceState !== 'forbidden');
	const tabItems = $derived<TabItem[]>([
		{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },
		...(canViewSource ? [{ value: 'compose', label: m.deploy(), icon: ConfigurationIcon }] : []),
		...(sourceState === 'available' && canReadStackSource
			? [{ value: 'inputs', label: m.stack_shared_inputs(), icon: ConfigsIcon }]
			: []),
		{ value: 'services', label: m.services(), icon: ServicesIcon },
		{ value: 'tasks', label: m.tasks(), icon: TasksIcon },
		...(hasPermission('networks:list', envId)
			? [{ value: 'networks', label: m.resource_networks_cap(), icon: NetworksIcon }]
			: []),
		...(hasPermission('volumes:list', envId) ? [{ value: 'volumes', label: m.resource_volumes_cap(), icon: VolumesIcon }] : []),
		...(hasPermission('swarm-secrets:list', envId)
			? [{ value: 'secrets', label: m.swarm_secrets_title(), icon: SecretsIcon }]
			: []),
		...(hasPermission('swarm-configs:list', envId)
			? [{ value: 'configs', label: m.swarm_configs_title(), icon: ConfigsIcon }]
			: [])
	]);
	const urlTab = useUrlTab<StackTab>({
		aliases: () => ({ config: 'compose', source: 'compose', deploy: 'compose' }),
		history: true,
		ready: () => sourceState !== 'loading',
		validTabs: () => tabItems.map((tab) => tab.value as StackTab),
		defaultTab: () => 'overview'
	});
	const selectedTab = $derived(urlTab.value);
	const observedSource = createQuery(() => ({
		queryKey: ['swarm', envId, 'observed-compose', stackName],
		queryFn: () => swarmService.getObservedStackCompose(stackName, envId),
		enabled: selectedTab === 'compose' && sourceState === 'missing' && hasPermission('swarm-services:read', envId),
		retry: false
	}));
	const servicesQuery = createQuery(() => ({
		...swarmStackServiceListQuery(data.environment, data.stackName, servicesRequestOptions),
		enabled: selectedTab === 'services',
		placeholderData: (previous, query) => (query?.queryKey[1] === data.envId ? previous : undefined)
	}));
	const tasksQuery = createQuery(() => ({
		...swarmStackTaskListQuery(data.environment, data.stackName, tasksRequestOptions),
		enabled: selectedTab === 'tasks',
		placeholderData: (previous, query) => (query?.queryKey[1] === data.envId ? previous : undefined)
	}));
	const services = $derived(servicesQuery.data ?? data.services);
	const tasks = $derived(tasksQuery.data ?? data.tasks);
	const relationServices = createQuery(() => ({
		queryKey: ['swarm', data.envId, 'stack-service-references', data.stackName],
		enabled: ['networks', 'volumes', 'secrets', 'configs'].includes(selectedTab),
		queryFn: () => swarmService.getStackServices(data.stackName, { pagination: { page: 1, limit: -1 } }, data.envId)
	}));

	async function refreshSource(showErrorToast = false) {
		if (!canReadStackSource) return;
		const result = await savedSource.refetch();
		if (showErrorToast && result.isError && sourceState === 'error') {
			toast.error(m.common_refresh_failed({ resource: `saved source (${stackName})` }));
		}
	}

	async function refresh() {
		isLoading.refresh = true;
		try {
			const [stackResult, servicesResult, tasksResult] = await Promise.all([
				stackQuery.refetch(),
				servicesQuery.refetch(),
				tasksQuery.refetch()
			]);

			if (stackResult.isError) {
				toast.error(m.common_refresh_failed({ resource: `${m.swarm_stack()} "${stackName}"` }));
			}

			if (servicesResult.isError) {
				toast.error(m.common_refresh_failed({ resource: `${m.services()} (${stackName})` }));
			}

			if (tasksResult.isError) {
				toast.error(m.common_refresh_failed({ resource: `${m.tasks()} (${stackName})` }));
			}
			if (canReadStackSource) {
				await refreshSource(true);
			}
		} finally {
			isLoading.refresh = false;
		}
	}

	function handleDelete() {
		openConfirmDialog({
			title: m.common_delete_title({ resource: m.swarm_stack() }),
			message: m.common_delete_confirm({ resource: m.swarm_stack() }),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: async () => {
					isLoading.remove = true;
					await handleApiResultWithCallbacks({
						result: await tryCatch(swarmService.removeStack(stackName, envId)),
						message: m.common_delete_failed({ resource: `${m.swarm_stack()} "${stackName}"` }),
						setLoadingState: (v) => (isLoading.remove = v),
						onSuccess: async () => {
							toast.success(m.common_delete_success({ resource: `${m.swarm_stack()} "${stackName}"` }));
							goto(resolve('/(app)/swarm/stacks'));
						}
					});
				}
			}
		});
	}

	function pruneFileVersions() {
		openConfirmDialog({
			title: m.swarm_stack_prune_file_versions(),
			message: m.swarm_stack_prune_file_versions_message(),
			confirm: {
				label: m.swarm_stack_prune_file_versions(),
				destructive: true,
				action: async () => {
					await handleApiResultWithCallbacks({
						result: await tryCatch(swarmService.pruneStackFileVersions(stackName, envId)),
						message: m.swarm_stack_prune_file_versions_failed(),
						onSuccess: async () => {
							toast.success(m.swarm_stack_prune_file_versions_done());
							await refresh();
						}
					});
				}
			}
		});
	}

	const actionButtons: ActionButton[] = $derived([
		...((sourceState === 'available' && hasPermission('swarm-stacks:update', envId)) ||
		(sourceState === 'missing' && hasPermission('swarm-stacks:create', envId))
			? [
					{
						id: 'edit',
						action: 'base' as const,
						placement: 'primary' as const,
						label: sourceState === 'missing' ? m.onboard_stack() : m.edit_stack(),
						icon: EditIcon,
						onclick: () =>
							goto(
								resourceDetailHref(
									resolve(
										`/(app)/swarm/stacks/new?${new URLSearchParams({ env: envId, [sourceState === 'missing' ? 'adoptStack' : 'fromStack']: stackName })}`
									)
								)
							),
						disabled: isMutating
					}
				]
			: []),
		...(source &&
		hasPermission('swarm-stacks:update', envId) &&
		hasPermission('swarm-services:read', envId) &&
		hasPermission('swarm-configs:read', envId) &&
		declaredExternalResources({ composeContent: source.composeContent, overrideContent: source.overrideContent, kind: 'configs' })
			.size
			? [
					{
						id: 'onboard-configs',
						action: 'base' as const,
						label: m.swarm_configs_onboard(),
						icon: ConfigsIcon,
						onclick: () =>
							goto(
								resourceDetailHref(
									resolve(
										`/(app)/swarm/stacks/new?${new URLSearchParams({ env: envId, fromStack: stackName, onboardConfigs: '1' })}`
									)
								)
							)
					}
				]
			: []),

		...(sourceState === 'available' && hasPermission('swarm-stacks:update', envId)
			? [
					{
						id: 'up',
						action: 'start' as const,
						label: m.deploy_saved_source(),
						icon: PlayIcon,
						onclick: () =>
							bringUpStack({
								name: stackName,
								environmentId: envId,
								setLoading: (loading) => (isLoading.up = loading),
								onSuccess: refresh
							}),
						loading: isLoading.up,
						disabled: isMutating
					}
				]
			: []),
		...(sourceState === 'available' &&
		hasPermission('swarm-stacks:update', envId) &&
		hasPermission('swarm-configs:delete', envId) &&
		hasPermission('swarm-secrets:delete', envId)
			? [
					{
						id: 'prune-file-versions',
						action: 'base' as const,
						label: m.swarm_stack_prune_file_versions(),
						icon: TrashIcon,
						onclick: pruneFileVersions
					}
				]
			: []),
		...(hasLiveStack && sourceState === 'available' && hasPermission('swarm-stacks:update', envId)
			? [
					{
						id: 'update-images',
						action: 'base' as const,
						placement: 'menu' as const,
						group: 'deploy' as const,
						label: m.swarm_stack_update_images(),
						icon: UpdateIcon,
						loading: isLoading.updateImages,
						disabled: isMutating,
						onclick: () =>
							confirmUpdateSwarmImages({
								target: { kind: 'stack', name: stackName },
								environmentId: envId,
								setLoading: (loading) => (isLoading.updateImages = loading),
								onSuccess: refresh
							})
					}
				]
			: []),
		...(hasLiveStack && hasPermission('swarm-stacks:update', envId)
			? [
					{
						id: 'down',
						action: 'stop' as const,
						label: m.common_down(),
						icon: StopIcon,
						onclick: () =>
							bringDownStack({
								name: stackName,
								environmentId: envId,
								setLoading: (loading) => (isLoading.down = loading),
								onSuccess: refresh
							}),
						loading: isLoading.down,
						disabled: isMutating
					}
				]
			: []),
		...(hasPermission('swarm-stacks:delete', envId)
			? [
					{
						id: 'remove',
						action: 'remove' as const,
						group: 'danger' as const,
						destructive: true,
						label: m.common_delete(),
						icon: TrashIcon,
						onclick: handleDelete,
						loading: isLoading.remove,
						disabled: isMutating
					}
				]
			: []),
		{
			id: 'refresh',
			action: 'refresh',
			placement: 'secondary',
			iconOnly: true,
			label: m.common_refresh(),
			onclick: refresh,
			loading: isLoading.refresh,
			disabled: isLoading.refresh
		}
	]);
</script>

<TabbedPageLayout backUrl="/swarm/stacks" {tabItems} {selectedTab} onTabChange={urlTab.select}>
	{#snippet headerInfo()}
		<ResourceHeaderIdentity icon={StacksIcon} title={stackName} />
	{/snippet}
	{#snippet headerActions()}
		<ActionButtonGroup buttons={actionButtons} />
	{/snippet}
	{#snippet tabContent()}
		<div class="flex min-h-0 flex-1 flex-col gap-4">
			{#if !hasLiveStack && canViewSource}
				<Card.Root>
					<Card.Content>
						<p class="text-sm">{m.swarm_stacks_not_deployed_files_found()}</p>
					</Card.Content>
				</Card.Root>
			{/if}

			<Tabs.Content value="services" layout="table">
				{#if services}
					<SwarmServicesTable
						{services}
						invalidateKey={queryKeys.swarm.stack(envId, data.stackName)}
						bind:requestOptions={servicesRequestOptions}
						onRetry={() => servicesQuery.refetch()}
						persistKey={`arcane-swarm-stack-services-table-${stackName}`}
						showEnvironment={false}
						showStack={false}
					/>
				{:else}<p role="status">{servicesQuery.error?.message ?? m.common_loading()}</p>{/if}
			</Tabs.Content>
			<Tabs.Content value="overview">
				<Card.Root
					><Card.Header><Card.Title>{m.details()}</Card.Title></Card.Header><Card.Content
						><div class="grid gap-4 sm:grid-cols-2">
							<KeyValueCard label={m.common_name()}>{stackName}</KeyValueCard>
							<KeyValueCard label={m.namespace()}>{stack?.namespace ?? stackName}</KeyValueCard>
							<KeyValueCard label={m.services()} valueFormat="custom"
								><a
									class="text-primary-text hover:underline"
									href={resourceDetailHref(
										resolve(`/(app)/swarm/stacks/[name]?env=${encodeURIComponent(envId)}&tab=services`, { name: stackName })
									)}>{stack?.services ?? m.unavailable()}</a
								></KeyValueCard
							>
							<KeyValueCard label={m.tasks()} valueFormat="custom"
								><a
									class="text-primary-text hover:underline"
									href={resourceDetailHref(
										resolve(`/(app)/swarm/stacks/[name]?env=${encodeURIComponent(envId)}&tab=tasks`, { name: stackName })
									)}>{stack?.runningTasks ?? m.unavailable()} / {stack?.desiredTasks ?? m.unavailable()}</a
								></KeyValueCard
							>
							<KeyValueCard label={m.source()}
								>{sourceState === 'available'
									? m.deployment_saved_stack()
									: sourceState === 'missing'
										? m.deployment_discovered()
										: m.unavailable()}</KeyValueCard
							>
							<KeyValueCard label={m.common_created()}
								>{formatRelativeTime(stack?.createdAt ?? '') || m.unavailable()}</KeyValueCard
							>
							<KeyValueCard label={m.deployment_last_updated()}>{formatOptionalDateTime(stack?.updatedAt)}</KeyValueCard>
						</div></Card.Content
					></Card.Root
				>
			</Tabs.Content>
			{#each ['networks', 'volumes', 'secrets', 'configs'] as kind (kind)}
				{@const externalNames =
					sourceState === 'available' &&
					source &&
					(kind === 'networks' || kind === 'volumes' || kind === 'secrets' || kind === 'configs')
						? declaredExternalResources({ composeContent: source.composeContent, overrideContent: source.overrideContent, kind })
						: new Set<string>()}
				<Tabs.Content value={kind} layout="table"
					>{#if selectedTab === kind}
						{#if relationServices.data}
							{#if kind === 'secrets' || kind === 'configs'}<SwarmKvScopedPanel
									{kind}
									environmentId={envId}
									{stackName}
									{externalNames}
									references={relationServices.data.data.flatMap((service) => service[kind] ?? [])}
									incomplete={relationServices.data.data.some((service) => service[kind] === undefined)}
								/>
							{:else if kind === 'networks' || kind === 'volumes'}<StackRelatedResources
									{kind}
									environmentId={envId}
									{stackName}
									{externalNames}
									services={relationServices.data.data}
								/>{/if}
						{:else}<p role="status">{relationServices.error?.message ?? m.common_loading()}</p>{/if}
					{/if}</Tabs.Content
				>
			{/each}
			<Tabs.Content value="tasks" layout="table">
				{#if tasks}
					<SwarmTasksTable
						{tasks}
						bind:requestOptions={tasksRequestOptions}
						onRetry={() => tasksQuery.refetch()}
						persistKey={`arcane-swarm-stack-tasks-table-${stackName}`}
						showEnvironment={false}
					/>
				{:else}<p role="status">{tasksQuery.error?.message ?? m.common_loading()}</p>{/if}
			</Tabs.Content>
			<Tabs.Content value="inputs">
				{#if sourceState === 'available' && selectedTab === 'inputs'}
					{#key envId + ':' + stackName}
						<StackSharedInputs environmentId={envId} stack={stackName} onSaved={() => refreshSource()} />
					{/key}
				{/if}
			</Tabs.Content>
			<Tabs.Content value="compose">
				<div class="space-y-4">
					{#if sourceState === 'available' && source}
						{#if selectedTab === 'compose'}<StackDeploymentCard name={stackName} environmentId={envId} />{/if}
						{#if source.files?.some((file) => file.needsSopsKey)}
							<p role="status" class="text-sm text-muted-foreground">{m.swarm_secret_needs_sops_key()}</p>
						{/if}
						<SourceDocument title={m.deployment_saved_compose()} value={source.composeContent} language="yaml" />
						{#if source.overrideContent}
							<SourceDocument title={m.compose_override_file()} value={source.overrideContent} language="yaml" />
						{/if}
					{:else if observedSource.data}
						<SourceDocument
							description={m.swarm_stack_observed_compose_description()}
							title={m.swarm_stack_observed_compose()}
							value={observedSource.data.composeContent}
							language="yaml"
						/>
					{:else if sourceState === 'loading' || (sourceState === 'missing' && observedSource.isFetching)}
						<p role="status">{m.swarm_stack_source_loading()}</p>
					{:else}
						<p role="status">
							{(sourceState === 'error' ? savedSource.error : observedSource.error)?.message ?? m.swarm_stack_source_load_error()}
						</p>
					{/if}
				</div>
			</Tabs.Content>
		</div>
	{/snippet}
</TabbedPageLayout>
