<script lang="ts">
	import type { Snippet } from 'svelte';

	import ResourceHeaderBand from '#lib/components/resource-detail/resource-header-band.svelte';
	import ResourceHeaderRow from '#lib/components/resource-detail/resource-header-row.svelte';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';

	let {
		backHref,
		identity,
		actions,
		controls,
		status
	}: {
		backHref: string;
		identity: Snippet;
		actions: Snippet<[size: 'icon' | 'default']>;
		controls?: Snippet;
		status: string;
	} = $props();

	const isMobile = new IsMobile({ honorLayoutMode: false });
</script>

<div class="sticky top-0 mb-2 border-b" data-source-editor-titlebar>
	<div class="max-w-full px-4 pt-3">
		<ResourceHeaderRow backUrl={backHref} headerInfo={identity}>
			{#snippet headerActions()}
				<div class="flex flex-wrap items-center justify-end gap-2" data-source-editor-actions>
					{@render actions(isMobile.current ? 'icon' : 'default')}
				</div>
			{/snippet}
		</ResourceHeaderRow>
		<ResourceHeaderBand>
			<p
				role="status"
				class="ml-auto max-w-full min-w-0 self-center truncate px-2 text-right text-xs text-muted-foreground"
				title={status}
			>
				{status}
			</p>
		</ResourceHeaderBand>
	</div>
</div>

{#if controls}
	<div class="flex min-w-0 flex-wrap items-center gap-2 px-3 pb-2 text-xs text-muted-foreground sm:px-6">
		{@render controls()}
	</div>
{/if}
