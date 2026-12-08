<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { createQueries, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import RemoveMenuItem from '#lib/components/arcane-table/cells/remove-menu-item.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import BackupResolveDialog from '#lib/components/gitops/backup-resolve-dialog.svelte';
	import BackupStateBadge from '#lib/components/gitops/backup-state-badge.svelte';
	import SettingsSection from '#lib/components/settings/settings-section.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { ClockIcon, AlertIcon, BackupIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { gitOpsSyncService } from '#lib/services/gitops-sync-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { environmentStore } from '#lib/stores/environment.store.svelte.js';
	import type { PaginatedWithCounts } from '#lib/types/base.js';
	import type { GitOpsSync, GitOpsSyncCounts } from '#lib/types/gitops.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { confirmAndRun } from '#lib/utils/bulk-actions.js';
	import { type EnvironmentPage, type EnvironmentRow } from '#lib/utils/environments.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import BackupPolicyTable from './backup-policy-table.svelte';
	type SyncRow = EnvironmentRow<GitOpsSync>;
	type SyncPage = EnvironmentPage<PaginatedWithCounts<GitOpsSync, GitOpsSyncCounts>>;

	let {
		syncs,
		requestOptions = $bindable(),
		onRetry,
		loading,
		refreshError,
		onEditSync
	}: {
		syncs?: SyncPage;
		requestOptions: SearchPaginationSortRequest;
		onRetry: () => Promise<unknown>;
		loading: boolean;
		refreshError?: unknown;
		onEditSync: (sync: GitOpsSync) => void;
	} = $props();

	const canDelete = (sync: SyncRow) => !settingsStore.readOnly && hasPermission('gitops:delete', sync.environmentId);
	const canPush = (sync: SyncRow) => hasPermission('gitops:backup', sync.environmentId);
	const canRunPush = (sync: SyncRow) =>
		!settingsStore.readOnly && canPush(sync) && hasPermission('gitops:sync', sync.environmentId);
	const canEditPush = (sync: SyncRow) =>
		!settingsStore.readOnly && canPush(sync) && hasPermission('gitops:update', sync.environmentId);

	const isLoading = $state({
		removing: false,
		syncing: false
	});
	let backupResolveOpen = $state(false);
	let backupDialogSync = $state<SyncRow | null>(null);

	const queryClient = useQueryClient();

	async function invalidateSyncs() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.gitOpsSyncs.listPrefix(environmentStore.shownKey) });
	}
	const historyFilter = $derived(page.url.searchParams.get('historyBackup'));

	function openBackupHistory(sync?: SyncRow) {
		const url = new URL(page.url.href);
		if (sync) url.searchParams.set('historyBackup', sync.environmentId + ':' + sync.id);
		else url.searchParams.delete('historyBackup');
		url.hash = 'backup-history';
		historyOptions = { pagination: { page: 1, limit: 20 } };
		void goto(url);
	}

	function openBackupResolve(sync: SyncRow) {
		backupDialogSync = sync;
		backupResolveOpen = true;
	}

	async function handleDisconnectBackup(sync: SyncRow) {
		const name = sync.projectName || sync.name;
		confirmAndRun({
			title: m.disconnect_backup_title({ name }),
			message: m.disconnect_backup_message(),
			confirmLabel: m.common_disconnect(),
			destructive: true,
			setLoading: (loading) => (isLoading.removing = loading),
			run: () => gitOpsSyncService.deleteSync(sync.environmentId, sync.id),
			failureMessage: m.disconnect_backup_failed(),
			onSuccess: async () => {
				toast.success(m.disconnect_backup_success());
				await invalidateSyncs();
			}
		});
	}

	async function handlePerformSync(sync: SyncRow) {
		isLoading.syncing = true;
		const result = await tryCatch(gitOpsSyncService.performSync(sync.environmentId, sync.id));
		await handleApiResultWithCallbacks({
			result,
			message: m.backup_failed(),
			setLoadingState: () => {},
			onSuccess: async () => {
				toast.success(m.backup_completed());
				await Promise.all([
					invalidateSyncs(),
					queryClient.invalidateQueries({ queryKey: queryKeys.gitOpsSyncs.detail(sync.environmentId, sync.id) })
				]);
			}
		});
		isLoading.syncing = false;
	}

	function backupSchedule(item: SyncRow) {
		const triggers: string[] = [];
		if (item.autoSync) triggers.push(m.git_backup_interval({ minutes: item.syncInterval }));
		if (item.backupOnSave) triggers.push(m.on_save());
		return triggers.join(' · ') || m.manual();
	}

	function browseBackup(sync: SyncRow, revision?: string, changes = false) {
		const url = new URL(page.url.href);
		url.searchParams.set('browse', sync.id);
		url.searchParams.set('backupEnvironment', sync.environmentId);
		if (revision) url.searchParams.set('revision', revision);
		if (changes) url.searchParams.set('backupDiff', '1');
		url.hash = '';
		void goto(url);
	}

	const historySubjects = $derived(
		(syncs?.data ?? []).filter(
			(row) => canPush(row) && (historyFilter ? historyFilter === row.environmentId + ':' + row.id : !!row.lastBackupAt)
		)
	);
	const historyLimit = $derived(historyFilter ? 20 : 10);
	const histories = createQueries(() => ({
		queries: historySubjects.map((sync) => ({
			queryKey: queryKeys.gitOpsSyncs.backupHistory(sync.environmentId, sync.id, historyLimit),
			queryFn: () => gitOpsSyncService.getBackupHistory(sync.environmentId, sync.id, historyLimit)
		}))
	}));
	type HistoryRow = { id: string; resource: string; date: string; summary: string; revision: string; sync: SyncRow };
	const historyRows = $derived(
		histories.flatMap((query, index): HistoryRow[] => {
			const sync = historySubjects[index];
			if (!sync) return [];
			return (query.data?.entries ?? []).map((entry) => ({
				id: `${sync.environmentId}:${sync.id}:${entry.commit}`,
				resource: sync.name,
				date: formatDateTimeShort(entry.date),
				summary: entry.message,
				revision: entry.commit,
				sync
			}));
		})
	);
	let historyOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });
	const historyItems = $derived.by(() => {
		const limit = historyOptions.pagination?.limit || 20;
		const page = historyOptions.pagination?.page ?? 1;
		const start = (page - 1) * limit;
		const search = historyOptions.search?.trim().toLowerCase() ?? '';
		const matching = historyRows.filter(({ resource, date, summary }) =>
			[resource, date, summary].some((field) => field.toLowerCase().includes(search))
		);
		return {
			data: limit < 0 ? matching : matching.slice(start, start + limit),
			pagination: {
				currentPage: page,
				totalPages: limit < 0 ? 1 : Math.ceil(matching.length / limit),
				totalItems: matching.length,
				itemsPerPage: limit
			}
		};
	});
	const historyColumns = [
		{ accessorKey: 'resource', title: m.common_name(), cell: HistoryName },
		{ accessorKey: 'summary', title: m.common_description() },
		{ accessorKey: 'date', title: m.common_created() }
	] satisfies ColumnSpec<HistoryRow>[];

	const rows = $derived(
		(syncs?.data ?? []).map((sync) => ({
			...sync,
			scope: sync.name,
			scopeDetail: sync.environmentName,
			actionName: sync.name,
			destination: `${m.git()} · ${sync.repository?.name ?? m.unavailable()}`,
			destinationDetail: [sync.branch, sync.backupDirectory].filter(Boolean).join(' · '),
			browseDestination: sync.backupDirectory ? () => browseBackup(sync) : undefined,
			schedule: backupSchedule(sync),
			lastRunAt: sync.lastBackupAt,
			edit: canEditPush(sync) ? () => onEditSync(sync) : undefined,
			run: canRunPush(sync) ? () => void handlePerformSync(sync) : undefined,
			runDisabled: isLoading.syncing
		}))
	);
</script>

<BackupPolicyTable
	{rows}
	pagination={syncs?.pagination}
	failedEnvironments={syncs?.failedEnvironments}
	bind:requestOptions
	{onRetry}
	{loading}
	{refreshError}
	hasExtraActions={canPush}
>
	{#snippet status(item)}<BackupStateBadge sync={item} />{/snippet}
	{#snippet extraActions(item)}
		{#if canPush(item)}
			<DropdownMenu.Item onclick={() => openBackupHistory(item)}>
				<ClockIcon class="size-4" />{m.history()}
			</DropdownMenu.Item>
			{#if !settingsStore.readOnly && item.backupState === 'needs_attention'}
				<DropdownMenu.Item onclick={() => openBackupResolve(item)}>
					<AlertIcon class="size-4" />{m.resolve()}
				</DropdownMenu.Item>
			{/if}
			{#if canDelete(item)}
				<RemoveMenuItem
					onclick={() => handleDisconnectBackup(item)}
					disabled={isLoading.removing}
					label={m.common_disconnect()}
				/>
			{/if}
		{/if}
	{/snippet}
</BackupPolicyTable>

{#if backupDialogSync}
	<BackupResolveDialog bind:open={backupResolveOpen} environmentId={backupDialogSync.environmentId} sync={backupDialogSync} />
{/if}

{#snippet HistoryName({ item }: { item: HistoryRow })}
	<TableIdentityCell icon={BackupIcon}>{item.resource}</TableIdentityCell>
{/snippet}

{#snippet HistoryActions({ item }: { item: HistoryRow })}
	<RowActionsMenu name={item.resource}>
		<DropdownMenu.Item onclick={() => browseBackup(item.sync, item.revision)}>
			<BackupIcon class="size-4" />{m.browse_backup_files()}
		</DropdownMenu.Item>
		<DropdownMenu.Item onclick={() => browseBackup(item.sync, item.revision, true)}>
			<ClockIcon class="size-4" />{m.view_changes()}
		</DropdownMenu.Item>
	</RowActionsMenu>
{/snippet}

{#snippet HistoryMobile({ item }: { item: HistoryRow })}
	<UniversalMobileCard
		{item}
		icon={{ component: BackupIcon }}
		title={() => item.resource}
		subtitle={() => item.summary}
		rowActions={HistoryActions}
	/>
{/snippet}

<SettingsSection id="backup-history" title={m.backup_history_section()} variant="plain">
	{#if historyFilter}
		<ArcaneButton action="base" customLabel={m.common_clear_filters()} onclick={() => openBackupHistory()} />
	{/if}
	<ArcaneTable
		contract="resource-backup-history"
		items={historyItems}
		columns={historyColumns}
		bind:requestOptions={historyOptions}
		mobileCard={HistoryMobile}
		rowActions={HistoryActions}
		withoutPagination={historyRows.length <= 20}
		selectionDisabled
		listOnly
		loading={histories.some((query) => query.isLoading)}
		refreshError={histories.find((query) => query.error)?.error}
	>
		{#snippet emptyState()}<p class="text-sm text-muted-foreground">
				{historyOptions.search ? m.common_no_results_found() : m.backup_history_empty()}
			</p>{/snippet}
	</ArcaneTable>
</SettingsSection>
