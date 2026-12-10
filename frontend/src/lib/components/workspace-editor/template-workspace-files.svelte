<script lang="ts">
	import type { Snippet } from 'svelte';

	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { TemplateBundle } from '#lib/types/template.js';
	import type { WorkspaceFileDraft } from '#lib/types/ui/workspace.js';
	import { composeTreeSplitProps } from '#lib/utils/compose-flow.js';
	import { workspaceFileBasename } from '#lib/utils/workspace-files.js';

	let {
		compose,
		env,
		bundle,
		entries = [],
		override,
		file
	}: {
		compose: Snippet;
		env: Snippet;
		bundle?: TemplateBundle;
		entries?: WorkspaceFileDraft[];
		override?: Snippet;
		file?: Snippet<[string]>;
	} = $props();
	let active = $state('compose');
	const files = $derived([
		{ key: 'compose', label: bundle?.composePath ?? 'compose.yaml' },
		...(bundle?.overrideContent ? [{ key: 'override', label: 'compose.override.yaml' }] : []),
		{ key: 'env', label: '.env' }
	]);
	const tree = $derived(
		entries.map(({ relativePath, isDirectory, content }) => ({
			path: relativePath,
			relativePath,
			name: workspaceFileBasename(relativePath),
			isDirectory: !!isDirectory,
			size: content?.length ?? 0
		}))
	);
</script>

<ResizableSplit
	{...composeTreeSplitProps}
	class="min-h-80 flex-1"
	ariaLabel={m.compose_editor_resize_files_panel()}
	persistKey="hivemind.files.split:template"
>
	{#snippet first()}
		<WorkspaceFileTreePanel entries={tree} leadingRows={files} selectedFile={active} onSelect={(key) => (active = key)} />
	{/snippet}
	{#snippet second()}
		<div class="flex min-h-80 flex-1 flex-col" class:hidden={active !== 'compose'}>
			{@render compose()}
		</div>
		<div class="flex min-h-80 flex-1 flex-col" class:hidden={active !== 'env'}>
			{@render env()}
		</div>
		{#if active === 'override'}
			<div class="flex min-h-80 flex-1 flex-col">{@render override?.()}</div>
		{:else if active.startsWith('file:')}
			{#key active}
				<div class="flex min-h-80 flex-1 flex-col">{@render file?.(active.slice(5))}</div>
			{/key}
		{/if}
	{/snippet}
</ResizableSplit>
