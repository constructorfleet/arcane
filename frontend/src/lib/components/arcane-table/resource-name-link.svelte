<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAnchorAttributes } from 'svelte/elements';

	import { cn } from '#lib/utils.js';

	type Action = (event: MouseEvent) => void;
	type Props = {
		children: Snippet;
		class?: string;
		hitArea?: 'line' | 'cell';
		title?: string;
		target?: HTMLAnchorAttributes['target'];
		rel?: string;
	} & ({ href: string; onclick?: Action } | { href?: never; onclick: Action });

	let { href, children, class: className, hitArea = 'line', title, target, rel, onclick }: Props = $props();
	const actionClass = $derived(
		cn(
			'group/resource-name relative flex min-w-0 cursor-pointer items-center gap-2 text-sm font-medium text-primary-text hover:underline focus-visible:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
			hitArea === 'cell' && 'resource-name-cell-hit-area',
			className
		)
	);
</script>

{#if href}
	<a
		data-resource-name-link
		data-name-action="link"
		data-hit-area={hitArea}
		{href}
		{target}
		{rel}
		class={actionClass}
		{title}
		{onclick}
	>
		{@render children()}
	</a>
{:else}
	<button
		type="button"
		data-resource-name-link
		data-name-action="button"
		data-hit-area={hitArea}
		class={actionClass}
		{title}
		{onclick}
	>
		{@render children()}
	</button>
{/if}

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
	:global(td:has(.resource-name-cell-hit-area) :is(a, button, [role='button'], [tabindex]):not(.resource-name-cell-hit-area)) {
		position: relative;
		z-index: 1;
	}
</style>
