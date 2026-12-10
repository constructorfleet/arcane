<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import TextInputWithLabel from '#lib/components/form/text-input-with-label.svelte';
	import RequestFailure from '#lib/components/states/request-failure.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import BrowseWorkspace from '#lib/components/workspace-editor/browse-workspace.svelte';
	import { BackupIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { gitOpsSyncService } from '#lib/services/gitops-sync-service.js';
	import { systemBackupService } from '#lib/services/system-backup-service.js';
	import { volumeBackupService } from '#lib/services/volume-backup-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { BackupFileEntry } from '#lib/types/backup.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { BackupFileBrowseRequest } from '#lib/types/ui/backup.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { WorkspaceFileEntry } from '#lib/types/workspace.js';
	import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission, isGlobalAdmin } from '#lib/utils/auth.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import type { WorkspaceDisplayEntry } from '#lib/utils/workspace-files.js';
	import { detectWorkspaceFileLanguage } from '#lib/utils/workspace-files.js';

	let {
		id,
		environmentId,
		source,
		recoveryKeyStored,
		restore = false,
		volumeName,
		hasWorkspaceChanges = false,
		onRestored
	}: {
		id: string;
		environmentId: string;
		source: 'system' | 'volume' | 'resources';
		recoveryKeyStored: boolean;
		restore?: boolean;
		volumeName?: string;
		hasWorkspaceChanges?: boolean;
		onRestored?: () => void | Promise<void>;
	} = $props();

	let request = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });
	const queryClient = useQueryClient();
	const canRestoreFiles = $derived(
		!settingsStore.readOnly &&
			(source === 'system'
				? isGlobalAdmin()
				: source === 'volume' && !!volumeName && hasPermission('volumes:backup', environmentId))
	);
	let selectedPaths = $state<string[]>([]);
	let selectAll = $state(false);
	let selectAllSearch = $state('');
	const restoreSearch = $derived(request.search?.trim() ?? '');
	const allMatching = $derived(selectAll && selectAllSearch === restoreSearch);
	let lastRestoreSearch = '';
	$effect(() => {
		if (restoreSearch !== lastRestoreSearch) selectAll = false;
		lastRestoreSearch = restoreSearch;
	});
	let restoringFiles = $state(false);
	let restoreFilesError = $state('');

	function coveringParent(path: string) {
		return selectedPaths.some((candidate) => path.startsWith(candidate + '/'));
	}

	function selectPath(path: string, checked: boolean) {
		selectedPaths = selectedPaths.filter((candidate) => candidate !== path && !(checked && candidate.startsWith(path + '/')));
		if (checked) selectedPaths = [...selectedPaths, path];
	}

	function selectMatches(checked: boolean) {
		selectAll = checked;
		selectAllSearch = restoreSearch;
		selectedPaths = [];
	}

	async function restoreFiles() {
		if (!canRestoreFiles || restoringFiles || (!allMatching && !selectedPaths.length) || (source === 'volume' && !volumeName))
			return;
		restoringFiles = true;
		restoreFilesError = '';
		const selection = {
			paths: selectedPaths,
			selectAll: allMatching,
			search: allMatching ? restoreSearch || undefined : undefined
		};
		const result = await tryCatch(
			source === 'system'
				? systemBackupService.restoreFiles(environmentId, id, keyToUse, selection)
				: volumeBackupService.restoreBackupFiles(volumeName ?? '', id, selection, environmentId)
		);
		if (result.error !== null) {
			restoringFiles = false;
			restoreFilesError = extractApiErrorMessage(result.error);
			return;
		}
		try {
			if (source === 'system') {
				const key = queryKeys.projects.environment(environmentId);
				await queryClient.cancelQueries({ queryKey: key });
				queryClient.removeQueries({ queryKey: key });
				toast.success(m.system_backups_restore_selection_success(), activityToastOptions(extractActivityId(result.data)));
			} else {
				toast.success(m.volumes_backup_restore_selection_success(), activityToastOptions(extractActivityId(result.data)));
			}
			await onRestored?.();
			await goto(backUrl);
		} finally {
			restoringFiles = false;
		}
	}

	const needsLocalKey = $derived(source === 'system' && environmentId === LOCAL_DOCKER_ENVIRONMENT_ID);
	let recoveryKey = $state('');
	let keyToUse = $state('');
	let submitCount = $state(0);
	const revision = $derived(source === 'resources' ? (page.url.searchParams.get('revision') ?? undefined) : undefined);
	const directory = $derived(page.url.searchParams.get('backupFolder') ?? '');
	const file = $derived(page.url.searchParams.get('backupFile') ?? '');
	async function readBackupFile() {
		if (source === 'system') return systemBackupService.readBackupFile(environmentId, id, file, keyToUse);
		if (source === 'volume') return volumeBackupService.readBackupFile(environmentId, id, file);
		return gitOpsSyncService.readBackupFile(environmentId, id, file, revision);
	}

	const content = createQuery(() => ({
		queryKey: ['backup-browser-content', source, environmentId, id, revision, file, submitCount],
		queryFn: readBackupFile,
		enabled: !restore && !!file && (!needsLocalKey || recoveryKeyStored || submitCount > 0),
		gcTime: 0,
		retry: false
	}));
	const showDiff = $derived(source === 'resources' && !!revision && page.url.searchParams.get('backupDiff') === '1');
	const diff = createQuery(() => ({
		queryKey: queryKeys.gitOpsSyncs.backupRevision(environmentId, id, revision ?? ''),
		queryFn: () => gitOpsSyncService.getBackupRevision(environmentId, id, revision ?? ''),
		enabled: showDiff
	}));

	const backUrl = $derived.by(() => {
		const url = new URL(page.url.href);
		for (const key of [
			'browse',
			'backupEnvironment',
			'backupFolder',
			'backupFile',
			'backupDiff',
			'revision',
			'restoreFiles',
			'volumeBackup'
		])
			url.searchParams.delete(key);
		return url.pathname + url.search;
	});

	const sync = createQuery(() => ({
		queryKey: ['backup-browser-source', environmentId, id],
		queryFn: () => gitOpsSyncService.getSync(environmentId, id),
		enabled: source === 'resources'
	}));
	const root = $derived(sync.data?.mode === 'backup' ? sync.data.backupDirectory : undefined);

	async function listBackupFolder(options: BackupFileBrowseRequest): Promise<Paginated<BackupFileEntry>> {
		if (source === 'system') return systemBackupService.browseFiles(environmentId, id, keyToUse, options);
		if (source === 'volume') return volumeBackupService.browseBackupFiles(id, options, environmentId);

		const folder = options.path ?? '';
		const path = folder ? root + '/' + folder : root;
		const result = await gitOpsSyncService.browseFiles(environmentId, id, path, revision);
		const search = options.search?.trim().toLowerCase() ?? '';
		const entries = result.files
			.filter(({ name }) => name.toLowerCase().includes(search))
			.map(({ name, type }) => ({
				name,
				path: folder ? folder + '/' + name : name,
				isDirectory: type === 'directory'
			}))
			.sort((a, b) => Number(b.isDirectory) - Number(a.isDirectory) || a.name.localeCompare(b.name));
		const { start = 0, limit = 20 } = options;
		return {
			data: entries.slice(start, start + limit),
			pagination: {
				currentPage: Math.floor(start / limit) + 1,
				totalPages: Math.max(1, Math.ceil(entries.length / limit)),
				totalItems: entries.length,
				itemsPerPage: limit
			}
		};
	}

	let showRestore = $state(false);
	let restoreName = $state('');
	let restoring = $state(false);
	let restoreError = $state('');
	const canRestore = $derived.by(() => {
		if (!revision || !sync.data || settingsStore.readOnly || !hasPermission('gitops:backup', environmentId)) return false;
		const target = sync.data.targetType;
		if (target === 'swarm_stack' || target === 'swarm_service') {
			return (
				hasPermission('swarm-stacks:create', environmentId) &&
				(target !== 'swarm_service' || hasPermission('swarm-services:create', environmentId))
			);
		}
		return environmentId === LOCAL_DOCKER_ENVIRONMENT_ID && hasPermission('projects:create', environmentId);
	});

	async function restoreCopy() {
		const name = restoreName.trim();
		if (!revision || !canRestore || !name || restoring) return;
		restoring = true;
		restoreError = '';
		const result = await tryCatch(gitOpsSyncService.restoreBackupCopy(environmentId, id, { name, revision }));
		restoring = false;
		if (result.error !== null) {
			restoreError = extractApiErrorMessage(result.error);
			return;
		}
		const restored = result.data;
		const query = new URLSearchParams({ env: environmentId, prev: page.url.pathname + page.url.search });
		switch (restored.kind) {
			case 'stack':
				query.set('tab', 'compose');
				await goto(`${resolve('/(app)/swarm/stacks/[name]', { name: restored.name })}?${query}`, { refreshAll: true });
				break;
			case 'service':
				query.set('fromStack', restored.name);
				query.set('serviceSource', '1');
				await goto(`${resolve('/(app)/swarm/services/source')}?${query}`, { refreshAll: true });
				break;
			case 'compose':
				if (restored.id) {
					query.set('tab', 'compose');
					await goto(`${resolve('/(app)/projects/[projectId]', { projectId: restored.id })}?${query}`, { refreshAll: true });
				}
				break;
		}
	}

	const files = createQuery(() => {
		const limit = request.pagination?.limit || 20;
		const options = {
			path: restore && request.search ? undefined : directory || undefined,
			search: request.search,
			limit,
			start: ((request.pagination?.page ?? 1) - 1) * limit
		};
		return {
			queryKey: ['backup-browser-files', source, environmentId, id, root, revision, options, submitCount],
			enabled: !showDiff && (source !== 'resources' || !!root) && (!needsLocalKey || recoveryKeyStored || submitCount > 0),
			gcTime: 0,
			queryFn: () => listBackupFolder(options)
		};
	});
	function workspaceEntry(file: BackupFileEntry): WorkspaceFileEntry {
		return { ...file, relativePath: file.path, modTime: '', size: -1, editable: false, isSymlink: false };
	}

	async function loadFolder(path: string): Promise<WorkspaceFileEntry[]> {
		const entries: WorkspaceFileEntry[] = [];
		let start = 0;
		for (;;) {
			const listing = await listBackupFolder({ path, start, limit: 100 });
			entries.push(...listing.data.map(workspaceEntry));
			start += listing.data.length;
			if (!listing.data.length || start >= listing.pagination.totalItems) return entries;
		}
	}

	const workspacePage = $derived.by(() => {
		const listing = files.data;
		if (!listing) return undefined;
		return {
			...listing,
			data: listing.data.map(workspaceEntry)
		};
	});

	function navigate(path: string) {
		selectAll = false;
		request = { pagination: { page: 1, limit: request.pagination?.limit ?? 20 } };
		const url = new URL(page.url.href);
		const folder = path.replace(/^\/+/, '');
		url.searchParams.delete('backupFile');
		if (folder) url.searchParams.set('backupFolder', folder);
		else url.searchParams.delete('backupFolder');
		void goto(url);
	}
	function movePage(direction: number) {
		request = {
			...request,
			pagination: { limit: request.pagination?.limit ?? 20, page: (request.pagination?.page ?? 1) + direction }
		};
	}

	function preview(path: string) {
		const url = new URL(page.url.href);
		url.searchParams.set('backupFile', path);
		void goto(url);
	}
</script>

{#snippet restoreSelection(entry: WorkspaceDisplayEntry)}
	{@const inherited = coveringParent(entry.path)}
	<input
		type="checkbox"
		class="size-4 shrink-0 accent-primary"
		aria-label={m.select_file_name({ name: entry.path })}
		checked={allMatching || inherited || selectedPaths.includes(entry.path)}
		indeterminate={!allMatching &&
			!inherited &&
			!selectedPaths.includes(entry.path) &&
			entry.isDirectory &&
			selectedPaths.some((path) => path.startsWith(entry.path + '/'))}
		disabled={!canRestoreFiles || allMatching || inherited || restoringFiles}
		onclick={(event) => event.stopPropagation()}
		onchange={(event) => selectPath(entry.path, event.currentTarget.checked)}
	/>
{/snippet}

{#snippet backupDocument()}
	{#if !file}
		<p class="p-4 text-sm text-muted-foreground">
			{m.volumes_workspace_select_file()}
		</p>
	{:else}
		{#if content.isError}
			<RequestFailure title={m.common_load_failed({ resource: file })} error={content.error} onRetry={() => content.refetch()} />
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

<ResourceDetailLayout
	{backUrl}
	title={restore ? m.volume_restore_files() : showDiff ? m.view_changes() : m.browse_backup_files()}
	icon={BackupIcon}
>
	{#if restore}
		{#if canRestoreFiles}
			<Alert.Root variant="warning" size="sm">
				<Alert.Description>
					{source === 'system' ? m.system_backups_restore_files_lifecycle_info() : m.volume_backup_restore_files_lifecycle_info()}
					{#if source === 'system'}{m.system_backups_restore_files_current_directory()}{/if}
					{m.volumes_backup_overwrite_warning()}
					{#if hasWorkspaceChanges}{m.volumes_backup_restore_discard_changes()}{/if}
				</Alert.Description>
			</Alert.Root>
		{:else}
			<p role="alert" class="text-destructive">{m.common_access_denied()}</p>
		{/if}
	{/if}
	{#if revision}<p class="text-sm text-muted-foreground">{m.backup_revision_label({ revision: revision.slice(0, 12) })}</p>{/if}
	{#if canRestore}
		{#if showRestore}
			<form
				class="max-w-md space-y-3"
				onsubmit={(event) => {
					event.preventDefault();
					void restoreCopy();
				}}
			>
				<TextInputWithLabel
					id="resource-backup-restore-name"
					label={m.restore_as_name()}
					value={restoreName}
					onChange={(value) => (restoreName = value)}
					error={restoreError || undefined}
				/>
				<div class="flex gap-2">
					<ArcaneButton action="cancel" onclick={() => (showRestore = false)} disabled={restoring} />
					<ArcaneButton
						action="confirm"
						customLabel={m.restore_saved_copy()}
						type="submit"
						loading={restoring}
						disabled={restoring || !restoreName.trim()}
					/>
				</div>
			</form>
		{:else}
			<ArcaneButton action="create" customLabel={m.restore_as_copy()} onclick={() => (showRestore = true)} />
		{/if}
	{/if}

	{#if needsLocalKey && (restore || !recoveryKeyStored || files.isError)}
		<form
			class="flex items-end gap-2"
			onsubmit={(event) => {
				event.preventDefault();
				keyToUse = recoveryKey.trim();
				selectedPaths = [];
				selectAll = false;
				submitCount += 1;
			}}
		>
			<TextInputWithLabel
				id="backup-browser-recovery-key"
				value={recoveryKey}
				onChange={(value) => (recoveryKey = value)}
				label={m.system_backups_recovery_key()}
				type="password"
			/>
			<ArcaneButton action="inspect" type="submit" customLabel={m.system_backups_load_files()} disabled={!recoveryKey.trim()} />
		</form>
	{/if}

	{#if !showDiff && (!needsLocalKey || recoveryKeyStored || submitCount > 0)}
		<input
			type="search"
			class="w-full rounded-md border bg-background px-3 py-2"
			aria-label={m.common_search()}
			placeholder={m.common_search()}
			value={request.search ?? ''}
			oninput={(event) => {
				request = {
					...request,
					search: event.currentTarget.value,
					pagination: { limit: request.pagination?.limit ?? 20, page: 1 }
				};
			}}
		/>
	{/if}

	{#if showDiff}
		{#if diff.isError}
			<RequestFailure title={m.error_backup_compare()} error={diff.error} onRetry={() => diff.refetch()} />
		{:else if diff.isPending}
			<p role="status">{m.common_loading()}</p>
		{:else if !diff.data.diffs?.length}
			<p class="text-sm text-muted-foreground">{m.no_file_changes()}</p>
		{:else}
			{#each diff.data.diffs as fileDiff (fileDiff.path)}
				<CodePanel title={fileDiff.path} value={fileDiff.patch} language="diff" statusBar={false} autoHeight readOnly />
			{/each}
		{/if}
	{:else if sync.isError || files.isError}
		<RequestFailure
			title={m.backup_file_browser_load_failed()}
			error={sync.error ?? files.error}
			onRetry={() => (sync.isError ? sync.refetch() : files.refetch())}
		/>
	{:else if source === 'resources' && sync.isSuccess && !root}
		<RequestFailure title={m.backup_file_browser_load_failed()} />
	{:else if workspacePage}
		{#key `${revision ?? ''}:${directory}:${request.search ?? ''}:${request.pagination?.page ?? 1}`}
			<BrowseWorkspace
				title={m.browse_backup_files()}
				rootLabel={root ?? m.backup_history_section()}
				folder={directory}
				{file}
				files={workspacePage.data}
				flatEntries={restore && !!request.search}
				onNavigate={navigate}
				loadFolder={restore ? undefined : loadFolder}
				selection={restore && canRestoreFiles ? restoreSelection : undefined}
				onOpen={restore ? undefined : preview}
				document={restore ? undefined : backupDocument}
			>
				{#snippet toolbar()}
					<div class="flex flex-wrap items-center gap-2">
						{#if workspacePage.pagination.totalPages > 1}
							<ArcaneButton
								action="base"
								customLabel={m.common_previous()}
								disabled={workspacePage.pagination.currentPage <= 1}
								onclick={() => movePage(-1)}
							/>
							<span>{workspacePage.pagination.currentPage} / {workspacePage.pagination.totalPages}</span>
							<ArcaneButton
								action="base"
								customLabel={m.common_next()}
								disabled={workspacePage.pagination.currentPage >= workspacePage.pagination.totalPages}
								onclick={() => movePage(1)}
							/>
						{/if}
					</div>
				{/snippet}
			</BrowseWorkspace>
		{/key}
	{:else if files.isFetching || (source === 'resources' && sync.isPending)}
		<p role="status" class="text-sm text-muted-foreground">{m.common_loading()}</p>
	{/if}
	{#if restore && canRestoreFiles}
		{#if restoreFilesError}<RequestFailure
				title={m.error_restore_backup_files()}
				error={restoreFilesError}
				variant="destructive-subtle"
			/>{/if}
		<div class="flex flex-wrap items-center gap-3">
			{#if workspacePage}
				<label class="flex items-center gap-2 text-sm">
					<input
						type="checkbox"
						class="size-4 accent-primary"
						checked={allMatching}
						disabled={restoringFiles}
						onchange={(event) => selectMatches(event.currentTarget.checked)}
					/>
					{restoreSearch ? m.backup_file_browser_select_all_matches() : m.select_all_backup_files()}
				</label>
			{/if}
			<ArcaneButton action="cancel" onclick={() => void goto(backUrl)} disabled={restoringFiles} />
			<ArcaneButton
				action="confirm"
				customLabel={m.volume_restore_files()}
				onclick={restoreFiles}
				loading={restoringFiles}
				disabled={!workspacePage || restoringFiles || (!allMatching && !selectedPaths.length)}
			/>
		</div>
	{/if}
</ResourceDetailLayout>
