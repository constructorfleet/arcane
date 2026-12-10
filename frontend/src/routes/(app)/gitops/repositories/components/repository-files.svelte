<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import RequestFailure from '#lib/components/states/request-failure.svelte';
	import BrowseWorkspace from '#lib/components/workspace-editor/browse-workspace.svelte';
	import { GitBranchIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import type { GitOpsBrowseResponse, GitRepository } from '#lib/types/gitops.js';
	import type { WorkspaceFileEntry } from '#lib/types/workspace.js';
	import { detectWorkspaceFileLanguage } from '#lib/utils/workspace-files.js';

	let { repository }: { repository: GitRepository } = $props();
	const branches = createQuery(() => ({
		queryKey: ['git-repository-branches', repository.id],
		queryFn: () => gitRepositoryService.getBranches(repository.id)
	}));
	const choices = $derived(branches.data?.branches ?? []);
	const branch = $derived(
		page.url.searchParams.get('branch') ?? choices.find((value) => value.isDefault)?.name ?? choices[0]?.name ?? ''
	);
	const folder = $derived(page.url.searchParams.get('path') ?? '');
	const file = $derived(page.url.searchParams.get('file') ?? '');
	const revision = $derived(page.url.searchParams.get('revision') ?? '');
	const details = $derived.by(() => {
		const url = new URL(page.url.href);
		for (const key of ['browse', 'branch', 'path', 'file', 'revision']) url.searchParams.delete(key);
		return url.pathname + url.search;
	});

	const listing = createQuery(() => ({
		queryKey: ['git-repository-files', repository.id, branch, folder, revision],
		queryFn: () => gitRepositoryService.browseFiles(repository.id, branch, folder, { revision }),
		enabled: !!branch
	}));
	const content = createQuery(() => ({
		queryKey: ['git-repository-file-content', repository.id, branch, revision, file],
		queryFn: () => gitRepositoryService.readPreview(repository.id, branch, file, revision),
		enabled: !!(branch && revision && file),
		gcTime: 0,
		retry: false
	}));

	function entries(data: GitOpsBrowseResponse): WorkspaceFileEntry[] {
		return data.files.map((entry) => ({
			name: entry.name,
			path: entry.path,
			relativePath: entry.path,
			size: entry.size ?? 0,
			modTime: '',
			isDirectory: entry.type === 'directory',
			isSymlink: false,
			editable: false
		}));
	}

	function navigate(nextFolder: string, nextFile = '', nextBranch = branch, nextRevision = listing.data?.revision ?? revision) {
		const url = new URL(page.url.href);
		for (const [key, value] of Object.entries({
			branch: nextBranch,
			path: nextFolder.replace(/^\//, ''),
			file: nextFile,
			revision: nextRevision
		})) {
			if (value) url.searchParams.set(key, value);
			else url.searchParams.delete(key);
		}
		void goto(url);
	}

	async function loadFolder(path: string) {
		return entries(
			await gitRepositoryService.browseFiles(repository.id, branch, path, { revision: listing.data?.revision ?? revision })
		);
	}

	function refresh() {
		if (branches.isError) void branches.refetch();
		else if (revision) navigate(folder, '', branch, '');
		else void listing.refetch();
	}
</script>

<ResourceDetailLayout title={repository.name} icon={GitBranchIcon} backUrl={details}>
	<label class="flex flex-wrap items-center gap-2 text-sm">
		{m.git_sync_branch()}
		<select
			class="max-w-full rounded-md border bg-background px-3 py-2"
			value={branch}
			onchange={(event) => navigate('', '', event.currentTarget.value, '')}
		>
			{#each choices as choice (choice.name)}
				<option value={choice.name}>{choice.name}</option>
			{/each}
		</select>
	</label>

	<div class="flex flex-wrap items-center gap-3">
		<ArcaneButton action="refresh" onclick={refresh} loading={branches.isFetching || listing.isFetching} />
		{#if revision || listing.data?.revision}
			<span class="text-sm text-muted-foreground"
				>{m.backup_revision_label({ revision: (revision || listing.data?.revision || '').slice(0, 12) })}</span
			>
		{/if}
	</div>

	{#if branches.isError || listing.isError}
		<RequestFailure
			title={branches.isError
				? m.error_repository_branches({ repository: repository.name })
				: m.error_repository_files({ repository: repository.name })}
			error={branches.error ?? listing.error}
			onRetry={() => (branches.isError ? branches.refetch() : listing.refetch())}
		/>
	{:else if listing.data}
		{#key `${branch}:${listing.data.revision ?? revision}:${folder}`}
			<BrowseWorkspace
				title={m.browse_files()}
				rootLabel={repository.name}
				{folder}
				{file}
				files={entries(listing.data)}
				onNavigate={(path) => navigate(path)}
				{loadFolder}
				onOpen={(path) => navigate(folder, path)}
			>
				{#snippet document()}
					{#if !file}
						<p class="p-4 text-sm text-muted-foreground">{m.volumes_workspace_select_file()}</p>
					{:else}
						{#if content.isError}
							<RequestFailure
								title={m.common_load_failed({ resource: file })}
								error={content.error}
								onRetry={() => content.refetch()}
							/>
						{:else if content.data}
							<CodePanel
								title={file}
								value={content.data.content}
								language={detectWorkspaceFileLanguage(file, content.data.content)}
								variant="plain"
								statusBar={false}
								autoHeight
								readOnly
							/>
						{:else if content.isFetching}
							<p role="status">{m.common_loading()}</p>
						{/if}
					{/if}
				{/snippet}
			</BrowseWorkspace>
		{/key}
	{:else if branches.isPending || listing.isFetching}
		<p role="status">{m.common_loading()}</p>
	{/if}
</ResourceDetailLayout>
