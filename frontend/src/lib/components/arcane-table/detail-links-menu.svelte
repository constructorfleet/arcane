<script lang="ts">
	import type { Snippet } from 'svelte';

	import type { TabItem } from '#lib/components/tab-bar/types.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { ViewDetailsIcon, DetailsIcon, RelatedIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		href,
		tabs,
		disabled = false,
		details,
		related
	}: {
		href: string;
		tabs: (TabItem & { visible?: boolean; related?: boolean })[];
		disabled?: boolean;
		details?: Snippet;
		related?: Snippet;
	} = $props();

	const visibleTabs = $derived.by(() => {
		const destinations = new Set<string>();
		return tabs.filter((tab) => {
			const destination = new URL(tab.href ?? tabHref(tab.value), 'http://arcane.local');
			destination.searchParams.sort();
			const key = destination.href;
			if (tab.visible === false || destinations.has(key)) return false;
			destinations.add(key);
			return true;
		});
	});
	const overview = $derived(visibleTabs.find((tab) => tab.value === 'overview'));
	const detailTabs = $derived(visibleTabs.filter((tab) => tab.value !== 'overview' && !tab.related));
	const relatedTabs = $derived(visibleTabs.filter((tab) => tab.value !== 'overview' && tab.related));

	function tabHref(tab: string) {
		const url = new URL(href, 'http://arcane.local');
		url.searchParams.set('tab', tab);
		return `${url.pathname}${url.search}${url.hash}`;
	}
</script>

{#if overview}
	<DropdownMenu.Item disabled={disabled || overview.disabled}>
		{#snippet child({ props })}
			<a {...props} href={disabled || overview.disabled ? undefined : (overview.href ?? tabHref('overview'))}>
				<ViewDetailsIcon class="size-4" />{m.common_view_details()}
			</a>
		{/snippet}
	</DropdownMenu.Item>
{/if}

{#snippet tabLinks(items: typeof visibleTabs)}
	{#each items as tab (tab.value)}
		{@const Icon = tab.icon ?? DetailsIcon}
		<DropdownMenu.Item disabled={disabled || tab.disabled}>
			{#snippet child({ props })}
				<a {...props} href={disabled || tab.disabled ? undefined : (tab.href ?? tabHref(tab.value))}>
					<Icon class="size-4" />{tab.label}
				</a>
			{/snippet}
		</DropdownMenu.Item>
	{/each}
{/snippet}

{#if detailTabs.length > 0 || details}
	<DropdownMenu.Sub>
		<DropdownMenu.SubTrigger {disabled}><DetailsIcon class="size-4" />{m.more_views()}</DropdownMenu.SubTrigger>
		<DropdownMenu.SubContent>
			{@render tabLinks(detailTabs)}
			{@render details?.()}
		</DropdownMenu.SubContent>
	</DropdownMenu.Sub>
{/if}

{#if relatedTabs.length > 0 || related}
	<DropdownMenu.Sub>
		<DropdownMenu.SubTrigger {disabled}><RelatedIcon class="size-4" />{m.related_resources()}</DropdownMenu.SubTrigger>
		<DropdownMenu.SubContent>
			{@render tabLinks(relatedTabs)}
			{@render related?.()}
		</DropdownMenu.SubContent>
	</DropdownMenu.Sub>
{/if}
