<script lang="ts" module>
	import type { ActionButton as ActionButtonType } from '#lib/components/action-button-group/index.js';
	export type ActionButton = ActionButtonType;

	export interface StatCardConfig {
		title: string;
		value: string | number;
		subtitle?: string;
		icon: import('#lib/icons/index.js').IconType;
		iconColor?: string;
		bgColor?: string;
		class?: string;
		onclick?: () => void;
		active?: boolean;
	}
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';

	import { ActionButtonGroup } from '#lib/components/action-button-group/index.js';
	import StatCard from '#lib/components/stat-card.svelte';
	import { cn } from '#lib/utils.js';

	interface Props {
		title: string;
		leading?: Snippet;
		subtitle?: string;
		actionButtons?: ActionButton[];
		statCards?: StatCardConfig[];
		mainContent: Snippet;
		additionalContent?: Snippet;
		class?: string;
	}

	let {
		title,
		leading,
		subtitle,
		actionButtons = [],
		statCards = [],
		mainContent,
		additionalContent,
		class: className = ''
	}: Props = $props();
</script>

<div class={cn('space-y-5 page-top-inset md:space-y-7', className)}>
	<header class="flex flex-col items-stretch justify-between gap-x-4 gap-y-2 sm:flex-row sm:flex-wrap sm:items-start sm:gap-y-0">
		{#if leading}
			<div class="flex min-w-0 items-center gap-2">
				{@render leading()}
				<h1 class="text-2xl font-bold sm:text-3xl">{title}</h1>
			</div>
		{:else}
			<h1 class="text-2xl font-bold sm:text-3xl">{title}</h1>
		{/if}
		<div class="w-full min-w-0 sm:w-auto sm:flex-1" data-slot="resource-list-actions">
			<ActionButtonGroup buttons={actionButtons} />
		</div>
		{#if subtitle}
			<p class="mt-1 w-full text-sm text-muted-foreground">{subtitle}</p>
		{/if}
		{#if statCards && statCards.length > 0}
			<div class="mt-2.5 flex w-full flex-wrap items-center gap-x-3 gap-y-1">
				{#each statCards as card, i (card.title ?? i)}
					<StatCard
						variant="mini"
						title={card.title}
						value={card.value}
						icon={card.icon}
						iconColor={card.iconColor}
						class={card.class}
						onclick={card.onclick}
						active={card.active}
					/>
					{#if i < statCards.length - 1}
						<span class="hidden h-4 w-px bg-border/60 sm:block" aria-hidden="true"></span>
					{/if}
				{/each}
			</div>
		{/if}
	</header>

	<div>
		{@render mainContent()}

		{#if additionalContent}
			{@render additionalContent()}
		{/if}
	</div>
</div>
