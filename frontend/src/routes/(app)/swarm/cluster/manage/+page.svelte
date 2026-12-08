<script lang="ts">
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { ArrowLeftIcon, ClusterIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';

	import ClusterPanel from '../components/cluster-panel.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const queryClient = useQueryClient();
	const backUrl = resolve('/(app)/swarm/cluster?tab=hosts');
</script>

<ResourcePageLayout title={m.swarm_cluster_manage_host()} subtitle={data.name}>
	{#snippet leading()}
		<ArcaneButton action="base" tone="outline" size="icon" href={backUrl} icon={ArrowLeftIcon} customLabel={m.common_back()} />
		<ClusterIcon class="size-6 shrink-0" />
	{/snippet}
	{#snippet mainContent()}
		{#key data.environmentId}
			<ClusterPanel environmentId={data.environmentId} onChanged={() => queryClient.invalidateQueries({ queryKey: ['swarm'] })} />
		{/key}
	{/snippet}
</ResourcePageLayout>
