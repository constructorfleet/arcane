<script lang="ts">
	import type { Snippet } from 'svelte';

	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { composeTreeSplitProps } from '#lib/utils/compose-flow.js';

	let { compose, env }: { compose: Snippet; env: Snippet } = $props();
	let active = $state('compose');
	const files = [
		{ key: 'compose', label: 'compose.yaml' },
		{ key: 'env', label: '.env' }
	];
</script>

<ResizableSplit
	{...composeTreeSplitProps}
	class="min-h-80 flex-1"
	ariaLabel={m.compose_editor_resize_files_panel()}
	persistKey="hivemind.files.split:template"
>
	{#snippet first()}
		<WorkspaceFileTreePanel entries={[]} leadingRows={files} selectedFile={active} onSelect={(key) => (active = key)} />
	{/snippet}
	{#snippet second()}
		<div class="flex min-h-80 flex-1 flex-col" class:hidden={active !== 'compose'}>
			{@render compose()}
		</div>
		<div class="flex min-h-80 flex-1 flex-col" class:hidden={active !== 'env'}>
			{@render env()}
		</div>
	{/snippet}
</ResizableSplit>
