<script lang="ts">
	import type { Snippet } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';

	import ResizableSplit from '#lib/components/resizable-split.svelte';
	import WorkspaceFileTreePanel from '#lib/components/workspace-file-tree-panel.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { composeTreeSplitProps } from '#lib/utils/compose-flow.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import type { WorkspaceDisplayEntry } from '#lib/utils/workspace-files.js';

	let {
		title = m.files(),
		rootLabel,
		folder = '',
		file,
		files,
		flatEntries = false,
		onNavigate,
		onOpen,
		loadFolder,
		selection,
		toolbar,
		document
	}: {
		title?: string;
		rootLabel: string;
		folder?: string;
		file?: string;
		files: WorkspaceDisplayEntry[];
		flatEntries?: boolean;
		onNavigate: (path: string) => void;
		onOpen?: (path: string) => void;
		loadFolder?: (path: string) => Promise<WorkspaceDisplayEntry[]>;
		selection?: Snippet<[WorkspaceDisplayEntry]>;
		toolbar?: Snippet;
		document?: Snippet;
	} = $props();

	const loaded = new SvelteMap<string, WorkspaceDisplayEntry[]>();
	const loading = new SvelteSet<string>();
	const entries = $derived([
		...new Map([...files, ...Array.from(loaded.values()).flat()].map((entry) => [entry.relativePath, entry])).values()
	]);
	const loadedFolders = $derived(loadFolder && !flatEntries ? new Set(loaded.keys()) : undefined);
	let failure = $state('');

	async function expand(path: string) {
		if (!loadFolder || loaded.has(path) || loading.has(path)) return;
		loading.add(path);
		failure = '';
		const result = await tryCatch(loadFolder(path));
		loading.delete(path);
		if (result.error !== null) {
			failure = extractApiErrorMessage(result.error);
			return;
		}
		loaded.set(path, result.data);
	}
</script>

{#snippet browser()}
	{@render toolbar?.()}
	{#if failure}<p role="alert" class="text-sm text-destructive">{failure}</p>{/if}
	<WorkspaceFileTreePanel
		{title}
		rootDestinationLabel={rootLabel}
		rootFolder={folder}
		{flatEntries}
		{entries}
		{loadedFolders}
		onOpenFolder={(path) => void expand(path)}
		onNavigateDirectory={onNavigate}
		onSelect={onOpen ? (key) => onOpen?.(key.slice(5)) : undefined}
		selectedFile={file ? 'file:' + file : ''}
		rowSelection={selection}
		emptyMessage={m.git_sync_browse_no_files()}
	/>
{/snippet}

{#if document}
	<ResizableSplit
		{...composeTreeSplitProps}
		class="min-h-80 flex-1"
		firstClass="flex min-h-64 flex-col"
		ariaLabel={m.compose_editor_resize_files_panel()}
		first={browser}
		second={document}
		persistKey="hivemind.files.split:browse"
	/>
{:else}
	<div class="flex min-h-64 flex-col">
		{@render browser()}
	</div>
{/if}
