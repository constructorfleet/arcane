<script lang="ts">
	import type { Snippet } from 'svelte';

	import * as Card from '#lib/components/ui/card/index.js';

	let {
		title,
		description,
		actions,
		children
	}: {
		title: string;
		description?: string;
		actions?: Snippet;
		children?: Snippet;
	} = $props();
</script>

<Card.Root>
	<Card.Header>
		<div class="flex flex-wrap items-center justify-between gap-3">
			<div class="min-w-0">
				<Card.Title><h2>{title}</h2></Card.Title>
				{#if description}<Card.Description>{description}</Card.Description>{/if}
			</div>
			{@render actions?.()}
		</div>
	</Card.Header>
	{#if children}<Card.Content>{@render children()}</Card.Content>{/if}
</Card.Root>
