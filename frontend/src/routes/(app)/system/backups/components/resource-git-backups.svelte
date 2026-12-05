<script module lang="ts">
	export type ResourceBackupActions = {
		canCreate: boolean;
		open: (intent: 'backup' | 'schedule') => void;
		refresh: () => Promise<unknown>;
		refreshing: boolean;
		statCards: ReturnType<typeof backupHeaderStats>;
	};
</script>

<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { type Snippet } from 'svelte';
	import { toast } from 'svelte-sonner';

	import GitOpsSyncFormSheet from '#lib/components/dialogs/gitops-sync-dialog.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { gitOpsSyncListQuery } from '#lib/query/gitops.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { gitOpsSyncService } from '#lib/services/gitops-sync-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import type { GitOpsSync, GitOpsSyncCounts } from '#lib/types/gitops.js';
	import type { GitOpsSyncCreate, GitOpsSyncUpdate } from '#lib/types/ui/gitops.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { extractApiErrorMessage, handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { destinationEnvironmentId, readableEnvironments } from '#lib/utils/environments.js';
	import { ResourceListPageState } from '#lib/utils/resource-list-page.svelte.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import { backupHeaderStats } from './backup-header-stats.js';
	import ResourceBackupSchedules from './resource-backup-schedules.svelte';

	let { layout }: { layout: Snippet<[ResourceBackupActions | undefined, Snippet, Snippet]> } = $props();
	const queryClient = useQueryClient();

	const pageState = new ResourceListPageState<SearchPaginationSortRequest>({
		pagination: { page: 1, limit: 20 }
	});
	let isSyncDialogOpen = $state(false);
	let intent = $state<'backup' | 'schedule'>('backup');
	let syncSession = $state(0);
	let syncToEdit = $state<GitOpsSync | null>(null);
	let pickedEnvironmentId = $state('');
	let isLoadingSync = $state(false);
	const createEnvironmentId = $derived(
		destinationEnvironmentId(pickedEnvironmentId, 'gitops:create', readableEnvironments('gitops:backup'))
	);
	const canCreate = $derived(readableEnvironments('gitops:create').some(({ id }) => hasPermission('gitops:backup', id)));

	const syncsQuery = createQuery(() => {
		const scope = pageState.scope;
		const repositoryId = page.url.searchParams.get('repository');
		return {
			...gitOpsSyncListQuery(scope, readableEnvironments('gitops:list'), {
				...pageState.requestOptions,
				sort: { column: 'name', direction: 'asc' },
				filters: { ...pageState.requestOptions.filters, mode: 'backup', ...(repositoryId ? { repositoryId } : {}) }
			}),
			placeholderData: (previous, query) => (query?.queryKey[1] === scope ? previous : undefined),
			select: (value) => ({ scope, value })
		};
	});
	const syncs = $derived(syncsQuery.data?.value);
	const resourcesReady = $derived(syncsQuery.data?.scope === pageState.scope);
	const isRefreshing = $derived(syncsQuery.isFetching && !syncsQuery.isPending);

	const saveSyncMutation = createMutation(() => ({
		mutationFn: ({
			sync,
			target,
			environmentId
		}: {
			sync: GitOpsSyncCreate | GitOpsSyncUpdate;
			target: GitOpsSync | null;
			environmentId: string;
		}) =>
			target
				? gitOpsSyncService.updateSync(target.environmentId, target.id, sync as GitOpsSyncUpdate)
				: gitOpsSyncService.createSync(environmentId, sync as GitOpsSyncCreate),
		onSuccess: async (result, { target }) => {
			if (!target && intent === 'backup') {
				if (result.lastBackupAt) toast.success(m.backup_completed());
				else toast.error(m.backup_failed(), { description: result.lastSyncError ?? result.backupFailureReason });
			} else {
				toast.success(m.resource_backup_schedule_saved());
			}
			await queryClient.invalidateQueries({ queryKey: queryKeys.gitOpsSyncs.listPrefix(pageState.scope) });
			isSyncDialogOpen = false;
		},
		onError: (error, { target }) => {
			const message = target || intent === 'schedule' ? m.resource_backup_schedule_save_failed() : m.backup_failed();
			toast.error(message, { description: extractApiErrorMessage(error) });
		}
	}));

	const syncCountsFallback: GitOpsSyncCounts = {
		totalSyncs: 0,
		activeSyncs: 0,
		successfulSyncs: 0,
		deploySyncs: 0,
		backupSyncs: 0,
		bidirectionalSyncs: 0
	};
	const syncCounts = $derived(resourcesReady ? (syncs?.counts ?? syncCountsFallback) : syncCountsFallback);

	let dialogTargetType = $state<string | undefined>(undefined);
	let dialogProjectId = $state<string | undefined>(undefined);

	afterNavigate(() => {
		const action = page.url.searchParams.get('action');
		const environmentId = page.url.searchParams.get('env') ?? '';
		if (action === 'create' && canCreate && !settingsStore.readOnly) {
			pickedEnvironmentId = environmentId;
			openCreateSyncDialog(
				page.url.searchParams.get('intent') === 'schedule' ? 'schedule' : 'backup',
				page.url.searchParams.get('targetType') ?? undefined,
				page.url.searchParams.get('projectId') ?? undefined
			);
		} else if (action === 'edit') {
			const syncId = page.url.searchParams.get('syncId');
			if (!syncId || !environmentId) return;
			void openEditSyncDialogById(environmentId, syncId);
		} else {
			return;
		}

		const newUrl = new URL(page.url.href);
		for (const param of ['action', 'intent', 'targetType', 'mode', 'projectId', 'syncId', 'env']) {
			newUrl.searchParams.delete(param);
		}
		void goto(`${resolve('/(app)/system/backups')}${newUrl.searchParams.size > 0 ? `?${newUrl.searchParams}` : ''}`, {
			replace: true,
			reset: false
		});
	});

	function openCreateSyncDialog(nextIntent: typeof intent, targetType?: string, projectId?: string) {
		intent = nextIntent;
		syncToEdit = null;
		dialogTargetType = targetType;
		dialogProjectId = projectId;
		syncSession += 1;
		isSyncDialogOpen = true;
	}

	function openEditSyncDialog(sync: GitOpsSync) {
		if (
			sync.mode !== 'backup' ||
			settingsStore.readOnly ||
			!hasPermission('gitops:update', sync.environmentId) ||
			!hasPermission('gitops:backup', sync.environmentId)
		)
			return;
		syncToEdit = sync;
		dialogTargetType = undefined;
		dialogProjectId = undefined;
		syncSession += 1;
		isSyncDialogOpen = true;
	}

	async function openEditSyncDialogById(environmentId: string, syncId: string) {
		const loaded = syncs?.data.find((item) => item.id === syncId && item.environmentId === environmentId);
		if (loaded) {
			openEditSyncDialog(loaded);
			return;
		}

		await handleApiResultWithCallbacks({
			result: await tryCatch(gitOpsSyncService.getSync(environmentId, syncId)),
			message: m.common_not_found_title({ resource: m.resource_sync_cap() }),
			setLoadingState: (value) => (isLoadingSync = value),
			onSuccess: (sync) => openEditSyncDialog({ ...sync, environmentId })
		});
	}

	function handleSyncDialogSubmit({ sync, isEditMode }: { sync: GitOpsSyncCreate | GitOpsSyncUpdate; isEditMode: boolean }) {
		saveSyncMutation.mutate({
			sync,
			target: isEditMode && syncToEdit?.id ? syncToEdit : null,
			environmentId: createEnvironmentId
		});
	}

	const statCards = $derived(backupHeaderStats(syncCounts.totalSyncs, syncCounts.activeSyncs, syncCounts.successfulSyncs));
</script>

{#snippet content()}
	<ResourceBackupSchedules
		{syncs}
		bind:requestOptions={pageState.requestOptions}
		onRetry={() => syncsQuery.refetch()}
		onEditSync={openEditSyncDialog}
		loading={syncsQuery.isPending}
		refreshError={syncsQuery.error}
	/>
{/snippet}

{#snippet dialogs()}
	{#if syncSession > 0}
		{#key syncSession}
			<GitOpsSyncFormSheet
				bind:open={isSyncDialogOpen}
				{syncToEdit}
				{intent}
				bind:environmentId={() => syncToEdit?.environmentId ?? createEnvironmentId, (value) => (pickedEnvironmentId = value)}
				targetType={dialogTargetType}
				projectId={dialogProjectId}
				onSubmit={handleSyncDialogSubmit}
				isLoading={saveSyncMutation.isPending || isLoadingSync}
			/>
		{/key}
	{/if}
{/snippet}

{@render layout(
	{
		canCreate,
		open: (nextIntent) => {
			pickedEnvironmentId = '';
			openCreateSyncDialog(nextIntent);
		},
		refresh: () => queryClient.invalidateQueries({ queryKey: queryKeys.gitOpsSyncs.all }),
		refreshing: isRefreshing,
		statCards
	},
	content,
	dialogs
)}
