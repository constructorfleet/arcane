<script lang="ts">
	import type { Snippet } from 'svelte';

	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import { m } from '#lib/paraglide/messages.js';

	let {
		size = $bindable(null),
		persistKey,
		persistStorage = 'session',
		onResizeEnd,
		first,
		second
	}: {
		size?: number | null;
		persistKey: string;
		persistStorage?: 'session' | 'local';
		onResizeEnd?: () => void;
		first: Snippet;
		second: Snippet;
	} = $props();
</script>

<ResizableSplit
	class="min-h-0 flex-1"
	variant="gap"
	handleSize={12}
	firstClass="flex min-h-0 flex-col"
	secondClass="flex min-h-0 flex-col"
	bind:size
	minSize={200}
	maxSize={480}
	minSecondSize={360}
	defaultRatio={0.2}
	fitFirst
	stackBelow={1024}
	ariaLabel={m.compose_editor_resize_files_panel()}
	{persistKey}
	{persistStorage}
	{onResizeEnd}
	{first}
	{second}
/>
