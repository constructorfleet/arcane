<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { KeyValueCard, KeyValueGrid } from '#lib/components/resource-detail/index.js';
	import PageCard from '#lib/components/resource-detail/page-card.svelte';
	import RequestFailure from '#lib/components/states/request-failure.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { deploymentInterval, deploymentRulesHref, resolveImageLabel } from '#lib/utils/deployment-rules.js';

	let { name, environmentId }: { name: string; environmentId: string } = $props();
	const policy = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'deployment-rule', name],
		queryFn: () => swarmService.getContinuousDeployment(name, environmentId)
	}));
	const canEdit = $derived(hasPermission('swarm-stacks:update', environmentId) && !settingsStore.current?.manualStackRelease);
	const deployPage = $derived.by(() => {
		const url = new URL((page.shallow?.url ?? page.url).href);
		url.searchParams.set('tab', 'deploy');
		return url.pathname + url.search;
	});
</script>

<PageCard title={m.swarm_continuous_deployment()} description={m.deployment_swarm_target()}>
	{#snippet actions()}
		{#if policy.data && canEdit}
			<div class="flex flex-wrap gap-2">
				<ArcaneButton
					action={policy.data.configured ? 'edit' : 'create'}
					tone="outline"
					customLabel={policy.data.configured ? m.deployment_rule_edit() : m.deployment_rule_add()}
					href={deploymentRulesHref(environmentId, {
						action: policy.data.configured ? 'edit' : 'add',
						stack: name,
						back: deployPage
					})}
				/>
				{#if policy.data.configured}
					<ArcaneButton
						action="remove"
						tone="outline"
						customLabel={m.deployment_rule_remove()}
						href={deploymentRulesHref(environmentId, { action: 'remove', stack: name, back: deployPage })}
					/>
				{/if}
			</div>
		{/if}
	{/snippet}
	{#if settingsStore.current?.manualStackRelease}
		<p class="text-sm text-muted-foreground">{m.deployment_rule_unavailable()}</p>
	{:else if policy.isError}
		<RequestFailure title={m.error_load_deployment_rule({ stack: name })} error={policy.error} onRetry={() => policy.refetch()} />
	{:else if policy.isPending}
		<p role="status">{m.common_loading()}</p>
	{:else if policy.data?.configured}
		<KeyValueGrid>
			<KeyValueCard label={m.common_status()} valueFormat="custom" compact>
				<span class={policy.data.enabled ? 'text-sm font-medium text-success' : 'text-sm font-medium text-muted-foreground'}>
					{policy.data.enabled ? m.common_enabled() : m.deployment_rule_paused()}
				</span>
			</KeyValueCard>
			<KeyValueCard label={m.deployment_rule_interval()} valueFormat="text" compact>
				{deploymentInterval(policy.data.intervalMinutes)}
			</KeyValueCard>
			<KeyValueCard label={m.deployment_rule_resolve_image()} valueFormat="text" compact>
				{resolveImageLabel(policy.data.resolveImage)}
			</KeyValueCard>
		</KeyValueGrid>
	{:else}
		<p class="text-sm text-muted-foreground">{m.deployment_rule_empty()}</p>
	{/if}
</PageCard>
