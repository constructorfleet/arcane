<script lang="ts">
	import type { Snippet } from 'svelte';

	import type { Paginated } from '#lib/types/base.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { WorkspaceFileEntry } from '#lib/types/workspace.js';

	import FileBreadcrumb from './file-breadcrumb.svelte';
	import FileList from './file-list.svelte';

	let {
		label,
		path,
		rootLabel,
		files,
		remotePage,
		remoteRequest = $bindable(),
		onNavigate,
		loadFolder,
		onBreadcrumb,
		onRefresh,
		onPreview,
		headerExtra
	}: {
		label: string;
		path: string;
		rootLabel: string;
		files: WorkspaceFileEntry[];
		remotePage?: Paginated<WorkspaceFileEntry>;
		remoteRequest?: SearchPaginationSortRequest;
		onNavigate: (path: string) => void;
		loadFolder?: (path: string) => Promise<WorkspaceFileEntry[]>;
		onBreadcrumb?: (path: string) => void;
		onRefresh: () => void;
		onPreview?: (file: WorkspaceFileEntry) => void;
		headerExtra?: Snippet;
	} = $props();
</script>

<section class="space-y-2 rounded-md border p-4" aria-label={label}>
	<FileBreadcrumb {path} {rootLabel} onNavigate={onBreadcrumb ?? onNavigate} />
	{@render headerExtra?.()}
	{#key path}
		<FileList
			{files}
			currentPath={path}
			pageSize={20}
			{remotePage}
			bind:remoteRequest
			minimal
			openFilesOnClick={!!onPreview}
			{onNavigate}
			{loadFolder}
			{onRefresh}
			{onPreview}
		/>
	{/key}
</section>
