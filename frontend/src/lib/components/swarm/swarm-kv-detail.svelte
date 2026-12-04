<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';

	import { ActionButtonGroup } from '#lib/components/action-button-group/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import { KeyValueCard } from '#lib/components/resource-detail/index.js';
	import RawInspect from '#lib/components/resource-detail/raw-inspect.svelte';
	import ResourceHeaderIdentity from '#lib/components/resource-detail/resource-header-identity.svelte';
	import StackSecretEditor from '#lib/components/swarm/stack-secret-editor.svelte';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import { ServicesIcon, OverviewIcon } from '#lib/icons/index.js';
	import TabbedPageLayout from '#lib/layouts/tabbed-page-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { SwarmKvSummary } from '#lib/types/ui/swarm.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { environmentHref, fetchAcrossEnvironments } from '#lib/utils/environments.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import {
		decodeBase64ToText,
		swarmKvFileEditHref,
		swarmKvSourceFile,
		swarmKvWorkspaceHref,
		type SwarmKvResource
	} from '#lib/utils/swarm-kv.js';
	import { detectWorkspaceFileLanguage, isSopsWorkspaceFile } from '#lib/utils/workspace-files.js';

	import SwarmServicesTable from '../../../routes/(app)/swarm/services/components/services-table.svelte';
	let { resource, item, environmentId }: { resource: SwarmKvResource; item: SwarmKvSummary; environmentId: string } = $props();
	const canListServices = $derived(hasPermission('swarm-services:list', environmentId));
	const stackName = $derived(item.spec.Labels?.['com.docker.stack.namespace'] ?? '');
	const serviceOwner = $derived(item.spec.Labels?.['app.getarcane.swarm.service-source']);
	const sourceName = $derived(stackName || serviceOwner || '');
	const tabs = useUrlTab({
		tabs: () => [
			{ value: 'overview', label: m.common_overview(), icon: OverviewIcon },

			{ value: 'services', label: m.services(), icon: ServicesIcon, visible: canListServices },
			{ value: 'inspect', label: m.common_inspect() }
		],
		defaultTab: () => 'overview',
		history: true
	});
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });
	const options = $derived({
		...requestOptions,
		filters: { ...requestOptions.filters, [resource.kind === 'secrets' ? 'secretId' : 'configId']: item.id }
	});
	const services = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'metadata-services', resource.kind, item.id, options],
		enabled: canListServices && tabs.value === 'services',
		queryFn: () =>
			fetchAcrossEnvironments([{ id: environmentId, name: environmentId }], options, (id, request, config) =>
				swarmService.getServices(request, id, config)
			)
	}));
	const source = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'stack-source', sourceName, !!serviceOwner],
		queryFn: () => swarmService.getStackSource(sourceName, environmentId, !!serviceOwner || undefined),
		enabled: !!sourceName && hasPermission('swarm-stacks:read', environmentId),
		retry: false
	}));
	const managedFile = $derived(source.data ? swarmKvSourceFile(source.data, resource.kind, item) : undefined);
	const secretEdit = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'secret-file-edit', item.id],
		queryFn: async () => (await swarmKvFileEditHref('secrets', item, environmentId)) ?? null,
		enabled:
			resource.kind === 'secrets' &&
			!source.isFetching &&
			!managedFile &&
			hasPermission(resource.permissions.update, environmentId),
		retry: false
	}));
	const editHref = $derived(
		managedFile && hasPermission('swarm-stacks:update', environmentId)
			? swarmKvWorkspaceHref(sourceName, environmentId, managedFile.relativePath, resource.kind, item.spec.Name, !!serviceOwner)
			: secretEdit.data
	);
	const contentPath = $derived(managedFile?.relativePath ?? item.spec.Name);
	const content = $derived(decodeBase64ToText(managedFile?.content ?? item.spec.Data ?? ''));
	const protectedFile = $derived(!!managedFile && (resource.kind === 'secrets' || isSopsWorkspaceFile(content)));

	const inspectMetadata = $derived.by(() => {
		const spec = { ...item.spec };
		delete spec.Data;
		return { ...item, spec };
	});

	async function revealFile() {
		if (!managedFile) return '';
		const file = await swarmService.revealStackSourceSecret(
			sourceName,
			environmentId,
			managedFile.relativePath,
			!!serviceOwner || undefined
		);
		return decodeBase64ToText(file.content);
	}
</script>

<TabbedPageLayout
	backUrl={resource.kind === 'secrets' ? '/swarm/secrets' : '/swarm/configs'}
	tabItems={tabs.items}
	selectedTab={tabs.value}
	onTabChange={tabs.select}
>
	{#snippet headerInfo()}
		<ResourceHeaderIdentity icon={resource.icon} title={item.spec.Name} appearance="plain" />
	{/snippet}
	{#snippet headerActions()}
		{#if editHref}
			<ActionButtonGroup
				buttons={[
					{
						id: 'edit',
						action: 'edit',
						placement: 'primary',
						label: m.common_edit(),
						onclick: () => {
							if (editHref) void goto(resourceDetailHref(editHref));
						}
					}
				]}
			/>
		{/if}
	{/snippet}
	{#snippet tabContent()}
		<Tabs.Content value="overview">
			<Card.Root
				><Card.Header><Card.Title>{m.details()}</Card.Title></Card.Header><Card.Content
					><div class="grid gap-4 sm:grid-cols-2">
						<KeyValueCard label={m.common_name()}>{item.spec.Name}</KeyValueCard>
						<KeyValueCard label={m.common_id()}>{item.id}</KeyValueCard>
						<KeyValueCard label={m.common_created()}>{formatRelativeTime(item.createdAt)}</KeyValueCard>
						<KeyValueCard label={m.common_updated()}>{formatRelativeTime(item.updatedAt)}</KeyValueCard>
						{#if item.spec.Driver?.Name}<KeyValueCard label={m.common_driver()}>{item.spec.Driver.Name}</KeyValueCard>{/if}
					</div></Card.Content
				></Card.Root
			>
			{#if stackName}<Card.Root
					><Card.Header><Card.Title>{m.linked_resources()}</Card.Title></Card.Header><Card.Content>
						<KeyValueCard label={m.owned_by()} valueFormat="custom"
							>{#if hasPermission('swarm-stacks:read', environmentId)}<a
									class="text-primary-text hover:underline"
									href={resourceDetailHref(
										environmentHref(resolve('/(app)/swarm/stacks/[name]', { name: stackName }), environmentId)
									)}>{stackName}</a
								>{:else}{stackName}{/if}</KeyValueCard
						>
					</Card.Content></Card.Root
				>{/if}
			{#if item.spec.Labels && Object.keys(item.spec.Labels).length}
				<Card.Root>
					<Card.Header>
						<Card.Title>{m.common_labels()}</Card.Title>
					</Card.Header>
					{#if item.spec.Labels && Object.keys(item.spec.Labels).length}
						<Card.Content>
							<pre class="overflow-auto text-xs break-all whitespace-pre-wrap">{JSON.stringify(item.spec.Labels, null, 2)}</pre>
						</Card.Content>
					{/if}
				</Card.Root>
			{/if}
			{#if protectedFile}
				<Card.Root>
					<Card.Header><Card.Title>{m.swarm_configs_content_label()}</Card.Title></Card.Header>
					<StackSecretEditor
						loadValue={revealFile}
						filePath={resource.kind === 'configs' ? contentPath : undefined}
						label={resource.kind === 'secrets' ? m.stack_secret_value() : m.swarm_configs_content_label()}
					/>
				</Card.Root>
			{:else if resource.kind === 'configs' && !source.isFetching && (managedFile || item.spec.Data !== undefined) && !isSopsWorkspaceFile(content)}
				<CodePanel
					title={m.swarm_configs_content_label()}
					value={content}
					language={detectWorkspaceFileLanguage(contentPath, content)}
					validationMode="none"
					autoHeight
					readOnly
				/>
				{#if !managedFile}
					<p class="text-sm text-muted-foreground">{m.swarm_config_runtime_readonly()}</p>
				{/if}
			{:else if resource.kind === 'secrets' && !source.isFetching}
				<Card.Root>
					<Card.Header>
						<Card.Title>{m.stack_secret_value()}</Card.Title>
						<Card.Description>{m.swarm_secret_runtime_unavailable()}</Card.Description>
					</Card.Header>
				</Card.Root>
			{/if}
		</Tabs.Content>
		<Tabs.Content value="inspect">
			<RawInspect data={inspectMetadata} />
		</Tabs.Content>
		<Tabs.Content value="services" layout="table"
			>{#if services.data}<SwarmServicesTable
					services={services.data}
					invalidateKey={['swarm', environmentId]}
					bind:requestOptions
					onRetry={() => services.refetch()}
					showEnvironment={false}
				/>{:else}<p role="status">{services.error?.message ?? m.common_loading()}</p>{/if}</Tabs.Content
		>
	{/snippet}
</TabbedPageLayout>
