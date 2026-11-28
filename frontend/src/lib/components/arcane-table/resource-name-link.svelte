<script lang="ts">
	import type { Snippet } from 'svelte';

	import { cn } from '#lib/utils.js';

	let {
		href,
		children,
		class: className,
		hitArea = 'line',
		title,
		onclick
	}: {
		href: string;
		children: Snippet;
		class?: string;
		hitArea?: 'line' | 'cell';
		title?: string;
		onclick?: (event: MouseEvent) => void;
	} = $props();
</script>

<a
	data-resource-name-link
	data-hit-area={hitArea}
	{href}
	class={cn(
		'group/resource-name relative flex min-w-0 items-center gap-2 text-sm font-medium text-primary-text hover:underline focus-visible:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
		hitArea === 'cell' && 'resource-name-cell-hit-area',
		className
	)}
	{title}
	{onclick}
>
	{@render children()}
</a>

<style>
	.resource-name-cell-hit-area {
		position: static;
	}

	:global(td:has(.resource-name-cell-hit-area)) {
		position: relative;
		overflow: clip;
	}

	:global(td .resource-name-cell-hit-area::after) {
		position: absolute;
		z-index: 0;
		inset: 0;
		border-radius: 0.25rem;
		content: '';
	}
</style>
