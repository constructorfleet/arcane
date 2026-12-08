<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { useQueryClient } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { ArrowLeftIcon, NodesIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { isInAppPath } from '#lib/utils/auth.js';
	import { previousResourcePath } from '#lib/utils/resource-navigation.js';

	import EasyJoinForm from '../components/easy-join-form.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const queryClient = useQueryClient();
	const fallback = resolve('/(app)/swarm/cluster?tab=hosts');
	const previous = $derived(previousResourcePath(page.url.href, fallback));
	const backUrl = $derived(isInAppPath(previous) ? previous : fallback);
</script>

<ResourcePageLayout title={m.swarm_easy_join_title()} subtitle={data.name}>
	{#snippet leading()}
		<ArcaneButton action="base" tone="outline" size="icon" href={backUrl} icon={ArrowLeftIcon} customLabel={m.common_back()} />
		<NodesIcon class="size-6 shrink-0" />
	{/snippet}
	{#snippet mainContent()}
		{#key data.managerEnvironmentId + ':' + data.targetEnvironmentId}
			<div class="max-w-3xl">
				<p class="text-sm text-muted-foreground">{m.swarm_easy_join_description()}</p>
				<EasyJoinForm
					managerEnvironmentId={data.managerEnvironmentId}
					targetEnvironmentId={data.targetEnvironmentId}
					onCancel={() => goto(backUrl)}
					onComplete={() => queryClient.invalidateQueries({ queryKey: ['swarm'] })}
				/>
			</div>
		{/key}
	{/snippet}
</ResourcePageLayout>
