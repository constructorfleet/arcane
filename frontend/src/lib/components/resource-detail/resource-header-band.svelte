<script lang="ts">
	import type { Snippet } from 'svelte';

	let { children }: { children: Snippet } = $props();
</script>

<div class="mt-4 -mb-px flex h-(--resource-header-band-height) min-w-0 items-stretch" data-slot="resource-header-band">
	{@render children()}
</div>

<style>
	[data-slot='resource-header-band'] {
		--resource-header-band-height: calc(var(--spacing) * 10 + 1px);
	}
</style>
