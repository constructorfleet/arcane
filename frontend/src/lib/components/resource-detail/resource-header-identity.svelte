<script lang="ts">
	import type { Snippet } from 'svelte';

	import type { IconType } from '#lib/icons/index.js';

	let {
		icon: Icon,
		title,
		appearance = 'accent',
		children
	}: {
		icon: IconType;
		title?: string;
		appearance?: 'accent' | 'badge' | 'plain';
		children?: Snippet;
	} = $props();
</script>

<div class="flex min-h-9 min-w-0 items-center gap-2">
	{#if appearance === 'badge'}
		<div class="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/10" data-slot="swarm-service-icon">
			<Icon class="size-5 text-primary" aria-hidden="true" />
		</div>
	{:else}
		<Icon class="size-5 shrink-0 {appearance === 'accent' ? 'text-primary' : ''}" aria-hidden="true" />
	{/if}
	{#if children}
		{@render children()}
	{:else}
		<h1 class="min-w-0 truncate font-semibold" {title}>{title}</h1>
	{/if}
</div>
