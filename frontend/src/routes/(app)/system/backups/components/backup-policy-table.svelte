<script module lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import type { SystemBackupPolicy, SystemVolumeBackupPolicy } from '#lib/types/backup.js';
	import { backupDestinationFromFlags, backupDestinationLabel, backupStatusLabel } from '#lib/utils/backups.js';

	export type BackupScheduleRow = {
		id: string;
		scope: string;
		scopeDetail?: string;
		actionName: string;
		destination: string;
		destinationDetail?: string;
		browseDestination?: () => void;
		schedule: string;
		lastRunAt?: string | null;
		status?: string;
		edit?: () => void;
		run?: () => void;
		runDisabled?: boolean;
	};

	type Policy = SystemBackupPolicy | SystemVolumeBackupPolicy;

	function policyScope(policy: Policy) {
		if (!('selectionMode' in policy)) return m.system();
		if (policy.selectionMode === 'all') return m.resource_volumes_cap();
		return policy.selectionMode === 'allowlist'
			? m.backup_scope_selected_volumes({ count: policy.volumeNames.length })
			: m.backup_scope_excluded_volumes({ count: policy.volumeNames.length });
	}

	export function backupPolicySchedules(
		policies: Policy[],
		actions: { edit?: (id: string) => void; run?: (id: string) => void }
	): BackupScheduleRow[] {
		const { edit, run } = actions;
		return policies.map((policy) => {
			const destination = backupDestinationLabel(backupDestinationFromFlags(policy.localEnabled, policy.s3Enabled));
			let status: string = m.common_enabled();
			if (!policy.enabled) status = m.common_disabled();
			else if (policy.lastRun) status = backupStatusLabel(policy.lastRun.status);
			return {
				id: policy.id,
				scope: policyScope(policy),
				actionName: policy.schedule,
				schedule: policy.schedule,
				destination,
				destinationDetail: policy.s3Enabled ? policy.s3DestinationName : undefined,
				lastRunAt: policy.lastRun?.createdAt,
				status,
				edit: edit && (() => edit(policy.id)),
				run: run && (() => run(policy.id))
			};
		});
	}
</script>

<script lang="ts" generics="Row extends BackupScheduleRow">
	import type { Snippet } from 'svelte';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import SettingsSection from '#lib/components/settings/settings-section.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { BackupIcon, EditIcon, PlayIcon } from '#lib/icons/index.js';
	import type { PaginationResponse } from '#lib/types/base.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { EnvironmentFailure } from '#lib/utils/environments.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';

	let {
		rows,
		pagination,
		failedEnvironments,
		requestOptions = $bindable({ pagination: { page: 1, limit: -1 } }),
		onRetry,
		loading,
		refreshError,
		status,
		hasExtraActions,
		extraActions,
		children
	}: {
		rows: Row[];
		pagination?: PaginationResponse;
		failedEnvironments?: EnvironmentFailure[];
		requestOptions?: SearchPaginationSortRequest;
		onRetry?: () => Promise<unknown>;
		loading?: boolean;
		refreshError?: unknown;
		status?: Snippet<[Row]>;
		hasExtraActions?: (item: Row) => boolean;
		extraActions?: Snippet<[Row]>;
		children?: Snippet;
	} = $props();
	const items = $derived({
		data: rows,
		pagination: pagination ?? { currentPage: 1, totalPages: 1, totalItems: rows.length, itemsPerPage: rows.length },
		failedEnvironments
	});
	const columns = [
		{ id: 'scope', title: m.common_scope(), cell: Scope },
		{ id: 'destination', title: m.git_backup_destination(), cell: Destination },
		{ accessorKey: 'schedule', title: m.jobs_schedule() },
		{ id: 'lastRun', title: m.backup_last_run(), cell: LastRun },
		{ id: 'status', title: m.common_status(), cell: Status }
	] satisfies ColumnSpec<Row>[];

	function lastRun(item: Row) {
		return item.lastRunAt ? formatDateTimeShort(item.lastRunAt) : '-';
	}
</script>

{#snippet Scope({ item }: { item: BackupScheduleRow })}
	<TableIdentityCell icon={BackupIcon}>
		<span>{item.scope}</span>
		{#snippet secondary()}{#if item.scopeDetail}{item.scopeDetail}{/if}{/snippet}
	</TableIdentityCell>
{/snippet}

{#snippet Destination({ item }: { item: BackupScheduleRow })}
	<div class="min-w-0">
		{item.destination}
		{#if item.browseDestination}
			<button
				class="block max-w-full truncate text-left text-xs text-primary-text hover:underline"
				aria-label={m.browse_backup_files()}
				onclick={item.browseDestination}>{item.destinationDetail}</button
			>
		{:else if item.destinationDetail}
			<span class="block truncate text-xs text-muted-foreground" title={item.destinationDetail}>{item.destinationDetail}</span>
		{/if}
	</div>
{/snippet}

{#snippet LastRun({ item }: { item: Row })}{lastRun(item)}{/snippet}
{#snippet Status({ item }: { item: Row })}
	{#if status}{@render status(item)}{:else}{item.status}{/if}
{/snippet}

{#snippet Actions({ item }: { item: Row })}
	{#if item.edit || item.run || hasExtraActions?.(item)}
		<RowActionsMenu name={item.actionName}>
			{#if item.edit}<DropdownMenu.Item onclick={item.edit}
					><EditIcon class="size-4" />{m.system_backups_configure()}</DropdownMenu.Item
				>{/if}
			{#if item.run}<DropdownMenu.Item onclick={item.run} disabled={item.runDisabled}
					><PlayIcon class="size-4" />{m.backup_run_now()}</DropdownMenu.Item
				>{/if}
			{@render extraActions?.(item)}
		</RowActionsMenu>
	{/if}
{/snippet}

{#snippet MobileDestination(item: BackupScheduleRow)}
	{@render Destination({ item })}
{/snippet}

{#snippet MobileStatus(item: Row)}
	{@render Status({ item })}
{/snippet}

{#snippet Mobile({ item }: { item: Row })}
	<UniversalMobileCard
		{item}
		icon={{ component: BackupIcon }}
		title={() => item.scope}
		subtitle={() => item.schedule}
		fields={[
			{ label: m.git_backup_destination(), getValue: () => item, type: 'component', component: MobileDestination, show: true },
			{ label: m.backup_last_run(), getValue: () => lastRun(item), show: true },
			{ label: m.common_status(), getValue: () => item, type: 'component', component: MobileStatus, show: true }
		]}
		rowActions={Actions}
	/>
{/snippet}

<SettingsSection id="backup-schedules" title={m.system_backups_schedules()} variant="plain">
	<ArcaneTable
		contract="backup-configurations"
		{items}
		{columns}
		bind:requestOptions
		{onRetry}
		{loading}
		{refreshError}
		rowActions={Actions}
		mobileCard={Mobile}
		selectionDisabled
		compactEmpty
		withoutSearch
		withoutPagination={!pagination || pagination.totalPages <= 1}
		listOnly
	>
		{#snippet emptyState()}<p class="text-sm text-muted-foreground">{m.system_backups_no_schedules()}</p>{/snippet}
	</ArcaneTable>
	{@render children?.()}
</SettingsSection>
