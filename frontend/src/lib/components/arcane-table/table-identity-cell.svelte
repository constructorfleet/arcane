<script module lang="ts">
	const statusColors = {
		green: 'bg-success',
		amber: 'bg-warning',
		red: 'bg-destructive',
		gray: 'bg-muted-foreground'
	} as const;

	export type IdentityStatus = keyof typeof statusColors;
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';

	import IconImage from '#lib/components/icon-image.svelte';
	import type { IconType } from '#lib/icons/index.js';
	import { cn } from '#lib/utils.js';

	let {
		icon: Icon,
		kind,
		status,
		imageUrl,
		imageAlt = '',
		class: className,
		secondary,
		children
	}: {
		icon: IconType;
		kind?: string;
		status?: IdentityStatus;
		imageUrl?: string | null;
		imageAlt?: string;
		class?: string;
		secondary?: Snippet;
		children: Snippet;
	} = $props();
</script>

<div data-table-identity data-resource-icon={kind} class={cn('flex min-w-0 items-center gap-3', className)}>
	<div
		data-identity-icon
		class="relative grid size-9 shrink-0 place-items-center rounded-lg border border-border bg-muted text-foreground"
	>
		{#if imageUrl}
			<IconImage
				src={imageUrl}
				alt={imageAlt}
				fallback={Icon}
				class="resource-name-icon text-foreground"
				containerClass="rounded-none bg-transparent ring-0"
			/>
		{:else}
			<Icon class="resource-name-icon" aria-hidden="true" />
		{/if}
		{#if status}
			<span
				data-identity-status={status}
				class={cn('absolute -top-0.5 -right-0.5 size-3 rounded-full border-2 border-background', statusColors[status])}
				aria-hidden="true"
			></span>
		{/if}
	</div>
	{#if secondary}
		<div class="flex min-w-0 flex-1 flex-col gap-0.5">
			{@render children()}
			{@render secondary()}
		</div>
	{:else}
		{@render children()}
	{/if}
</div>
