<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import FileBrowser from '#lib/components/file-browser/file-browser.svelte';
	import TextInputWithLabel from '#lib/components/form/text-input-with-label.svelte';
	import { BackupIcon } from '#lib/icons/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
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
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	let {
		id,
		environmentId,
		source,
		recoveryKeyStored
	}: {
		id: string;
		environmentId: string;
		source: 'system' | 'volume' | 'resources';
		recoveryKeyStored: boolean;
	} = $props();

	const needsLocalKey = $derived(source === 'system' && environmentId === LOCAL_DOCKER_ENVIRONMENT_ID);
	let recoveryKey = $state('');
	let keyToUse = $state('');
	let submitCount = $state(0);
	let request = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });
	const revision = $derived(source === 'resources' ? (page.url.searchParams.get('revision') ?? undefined) : undefined);
	const directory = $derived(page.url.searchParams.get('backupFolder') ?? '');
	const backUrl = $derived.by(() => {
		const url = new URL(page.url.href);
		for (const key of ['browse', 'backupEnvironment', 'backupFolder', 'revision']) url.searchParams.delete(key);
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
			path: directory || undefined,
			search: request.search,
			limit,
			start: ((request.pagination?.page ?? 1) - 1) * limit
		};
		return {
			queryKey: ['backup-browser-files', source, environmentId, id, root, revision, options, submitCount],
			enabled: (source !== 'resources' || !!root) && (!needsLocalKey || recoveryKeyStored || submitCount > 0),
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
		request = { pagination: { page: 1, limit: request.pagination?.limit ?? 20 } };
		const url = new URL(page.url.href);
		const folder = path.replace(/^\/+/, '');
		if (folder) url.searchParams.set('backupFolder', folder);
		else url.searchParams.delete('backupFolder');
		void goto(url);
	}
</script>

<ResourceDetailLayout {backUrl} title={m.browse_backup_files()} icon={BackupIcon}>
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

	{#if needsLocalKey && (!recoveryKeyStored || files.isError)}
		<form
			class="flex items-end gap-2"
			onsubmit={(event) => {
				event.preventDefault();
				keyToUse = recoveryKey.trim();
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

	{#if sync.isError || files.isError}
		<p role="alert" class="text-sm text-destructive">{extractApiErrorMessage(sync.error ?? files.error)}</p>
	{:else if source === 'resources' && sync.isSuccess && !root}
		<p role="alert" class="text-sm text-destructive">{m.backup_file_browser_load_failed()}</p>
	{:else if workspacePage}
		<FileBrowser
			label={m.browse_backup_files()}
			path={'/' + directory}
			rootLabel={root ?? m.backup_history_section()}
			files={workspacePage.data}
			remotePage={workspacePage}
			bind:remoteRequest={request}
			onNavigate={navigate}
			{loadFolder}
			onRefresh={() => void files.refetch()}
		/>
	{:else if files.isFetching || (source === 'resources' && sync.isPending)}
		<p role="status" class="text-sm text-muted-foreground">{m.common_loading()}</p>
	{/if}
</ResourceDetailLayout>
