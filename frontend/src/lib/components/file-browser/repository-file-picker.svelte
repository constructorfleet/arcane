<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import type { Snippet } from 'svelte';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import BrowseWorkspace from '#lib/components/workspace-editor/browse-workspace.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import type { FileTreeNode } from '#lib/types/gitops.js';
	import type { WorkspaceFileEntry } from '#lib/types/workspace.js';

	let {
		repositoryId,
		branch,
		onSelect,
		onCancel,
		description,
		rootPath = '',
		fileFilter = () => true,
		fileBadge,
		footerHint
	}: {
		repositoryId: string;
		branch: string;
		onSelect: (path: string) => void;
		onCancel: () => void;
		description: string;
		rootPath?: string;
		fileFilter?: (file: FileTreeNode) => boolean;
		fileBadge?: Snippet<[FileTreeNode]>;
		footerHint?: Snippet;
	} = $props();

	let folder = $state('');
	const current = $derived([rootPath, folder].filter(Boolean).join('/'));
	const listing = createQuery(() => ({
		queryKey: queryKeys.gitRepositories.files(repositoryId, branch, current),
		queryFn: () => gitRepositoryService.browseFiles(repositoryId, branch, current),
		enabled: !!repositoryId && !!branch
	}));

	function relative(path: string) {
		return rootPath && path.startsWith(rootPath + '/') ? path.slice(rootPath.length + 1) : path;
	}

	function entries(files: FileTreeNode[]) {
		return files
			.filter((file) => file.type === 'directory' || fileFilter(file))
			.map((file): WorkspaceFileEntry => ({
				name: file.name,
				path: relative(file.path),
				relativePath: relative(file.path),
				size: file.size ?? 0,
				modTime: '',
				isDirectory: file.type === 'directory',
				isSymlink: false,
				editable: false
			}));
	}

	async function loadFolder(path: string) {
		const nested = [rootPath, path].filter(Boolean).join('/');
		return entries(
			(await gitRepositoryService.browseFiles(repositoryId, branch, nested, { revision: listing.data?.revision })).files
		);
	}
</script>

<div class="space-y-2">
	<h3 class="text-sm font-medium">{m.git_sync_browse_files_title()}</h3>
	<p class="text-sm text-muted-foreground">{description}</p>
	{#if listing.isError}
		<p role="alert" class="text-sm text-destructive">{listing.error.message}</p>
	{:else if listing.data}
		{#key folder}
			<BrowseWorkspace
				title={m.git_sync_browse_files_title()}
				{folder}
				rootLabel={rootPath || m.git_sync_browse_root()}
				files={entries(listing.data.files)}
				onNavigate={(path) => (folder = path.replace(/^\//, ''))}
				{loadFolder}
				onOpen={onSelect}
			>
				{#snippet selection(entry)}
					{#if fileBadge && !entry.isDirectory}
						{@render fileBadge({ name: entry.name, type: 'file', path: entry.path, size: entry.size })}
					{/if}
				{/snippet}
			</BrowseWorkspace>
		{/key}
	{:else}
		<p role="status">{m.common_loading()}</p>
	{/if}
	{@render footerHint?.()}
	<ArcaneButton action="cancel" onclick={onCancel} />
</div>
