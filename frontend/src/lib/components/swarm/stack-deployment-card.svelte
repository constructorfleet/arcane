<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import PageCard from '#lib/components/resource-detail/page-card.svelte';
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
			<ArcaneButton
				action="base"
				tone="outline"
				customLabel={policy.data.configured ? m.deployment_rule_edit() : m.deployment_rule_add()}
				href={deploymentRulesHref(environmentId, {
					action: policy.data.configured ? 'edit' : 'add',
					stack: name,
					back: deployPage
				})}
			/>
		{/if}
	{/snippet}
	{#if settingsStore.current?.manualStackRelease}
		<p class="text-sm text-muted-foreground">{m.deployment_rule_unavailable()}</p>
	{:else if policy.isError}
		<p role="alert">{policy.error.message}</p>
	{:else if policy.isPending}
		<p role="status">{m.common_loading()}</p>
	{:else if policy.data?.configured}
		<p class="flex flex-wrap gap-x-4 gap-y-1 text-sm">
			<strong>{policy.data.enabled ? m.swarm_continuous_deployment_enabled() : m.deployment_rule_paused()}</strong>
			<span>{deploymentInterval(policy.data.intervalMinutes)}</span>
			<span>{m.deployment_rule_resolve_image()} · {resolveImageLabel(policy.data.resolveImage)}</span>
		</p>
	{:else}
		<p class="text-sm text-muted-foreground">{m.deployment_rule_empty()}</p>
	{/if}
</PageCard>
