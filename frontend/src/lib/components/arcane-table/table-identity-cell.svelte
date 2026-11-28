<script lang="ts">
	import type { Snippet } from 'svelte';

	import IconImage from '#lib/components/icon-image.svelte';
	import type { IconType } from '#lib/icons/index.js';
	import { cn } from '#lib/utils.js';

	let {
		icon: Icon,
		kind,
		iconClass,
		imageUrl,
		imageAlt = '',
		iconContainerClass,
		class: className,
		children
	}: {
		icon: IconType;
		kind?: string;
		iconClass?: string;
		imageUrl?: string | null;
		imageAlt?: string;
		iconContainerClass?: string;
		class?: string;
		children: Snippet;
	} = $props();
</script>

<div data-table-identity data-resource-icon={kind} class={cn('flex min-w-0 items-center gap-2', className)}>
	{#if imageUrl !== undefined || iconContainerClass}
		<IconImage
			src={imageUrl}
			alt={imageAlt}
			fallback={Icon}
			class={cn('resource-name-icon', iconClass)}
			containerClass={cn('shrink-0', iconContainerClass)}
		/>
	{:else}
		<Icon class={cn('resource-name-icon text-muted-foreground', iconClass)} aria-hidden="true" />
	{/if}
	{@render children()}
</div>
