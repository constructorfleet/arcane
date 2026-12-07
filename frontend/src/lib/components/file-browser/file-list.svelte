<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { SvelteMap } from 'svelte/reactivity';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec, type MobileFieldVisibility } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import {
		ArrowDownIcon,
		ArrowRightIcon,
		FolderOpenIcon,
		FileTextIcon,
		DownloadIcon,
		TrashIcon,
		EyeOnIcon,
		ClockIcon,
		RestartIcon,
		ExternalLinkIcon
	} from '#lib/icons/index.js';
	import * as m from '#lib/paraglide/messages.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { WorkspaceFileEntry } from '#lib/types/workspace.js';
	import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
	import { bytes, formatDateTimeShort, instantEpochMilliseconds } from '#lib/utils/formatting.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import RowActionsMenu from './row-actions-menu.svelte';

	let {
		files,
		currentPath,
		persistKey = 'arcane-file-browser-table',
		onNavigate,
		loadFolder,
		onRefresh,
		onDelete,
		onDownload,
		onPreview,
		onRestoreFromBackup,
		minimal = false,
		pageSize,
		openFilesOnClick = false,
		remotePage,
		remoteRequest = $bindable()
	}: {
		files: WorkspaceFileEntry[];
		currentPath: string;
		persistKey?: string;
		onNavigate: (path: string) => void;
		loadFolder?: (path: string) => Promise<WorkspaceFileEntry[]>;
		onRefresh: () => void;
		onDelete?: (file: WorkspaceFileEntry) => Promise<unknown>;
		onDownload?: (file: WorkspaceFileEntry) => Promise<void>;
		onPreview?: (file: WorkspaceFileEntry) => void;
		onRestoreFromBackup?: (file: WorkspaceFileEntry) => void;
		minimal?: boolean;
		pageSize?: number;
		openFilesOnClick?: boolean;
		remotePage?: Paginated<WorkspaceFileEntry>;
		remoteRequest?: SearchPaginationSortRequest;
	} = $props();

	// Kept for component API compatibility with callers that pass the current path.
	// svelte-ignore state_referenced_locally
	void currentPath;

	let requestOptions = $state<SearchPaginationSortRequest>({
		pagination: { page: 1, limit: untrack(() => pageSize ?? 100) },
		sort: { column: 'name', direction: 'asc' }
	});

	let mobileFieldVisibility = $state<Record<string, boolean>>({});
	// Bound to ArcaneTable so mobile visibility preferences can persist externally.
	// svelte-ignore state_referenced_locally
	void mobileFieldVisibility;

	function compareByColumn(
		a: WorkspaceFileEntry,
		b: WorkspaceFileEntry,
		column: string,
		modTimeMs: Map<WorkspaceFileEntry, number> | null
	): number {
		switch (column) {
			case 'size':
				return Number(a.size) - Number(b.size);
			case 'modTime':
				return (modTimeMs?.get(a) ?? 0) - (modTimeMs?.get(b) ?? 0);
			case 'name':
			default:
				return a.name.localeCompare(b.name);
		}
	}

	const sortedFiles = $derived.by(() => {
		const sortColumn = requestOptions?.sort?.column ?? 'name';
		const direction = requestOptions?.sort?.direction === 'desc' ? -1 : 1;
		const items = files.slice();
		// Parse once per row instead of per comparison.
		const modTimeMs = sortColumn === 'modTime' ? new Map(items.map((f) => [f, instantEpochMilliseconds(f.modTime) ?? 0])) : null;
		return items.sort((a, b) => {
			if (a.isDirectory !== b.isDirectory) {
				return a.isDirectory ? -1 : 1;
			}
			const diff = compareByColumn(a, b, sortColumn, modTimeMs);
			if (diff !== 0) return diff * direction;
			return a.name.localeCompare(b.name);
		});
	});

	type FileRow = WorkspaceFileEntry & { id: string; depth: number };
	type FolderState = { status: 'loading' } | { status: 'ready'; children: WorkspaceFileEntry[] };
	const expanded = new SvelteMap<string, FolderState>();

	async function toggleFolder(item: WorkspaceFileEntry) {
		if (expanded.delete(item.path)) return;
		if (!loadFolder) return;

		const loading: FolderState = { status: 'loading' };
		expanded.set(item.path, loading);
		const result = await tryCatch(loadFolder(item.path));
		if (expanded.get(item.path) !== loading) return;
		if (result.error) {
			expanded.delete(item.path);
			toast.error(m.common_load_failed({ resource: item.name }), { description: result.error.message });
			return;
		}
		const children = result.data
			.slice()
			.sort((left, right) => Number(right.isDirectory) - Number(left.isDirectory) || left.name.localeCompare(right.name));
		expanded.set(item.path, { status: 'ready', children });
	}

	function flattenRows(entries: WorkspaceFileEntry[], depth = 0): FileRow[] {
		return entries.flatMap((file): FileRow[] => {
			const row = { ...file, id: file.path, depth };
			const folder = file.isDirectory ? expanded.get(file.path) : undefined;
			return folder?.status === 'ready' ? [row, ...flattenRows(folder.children, depth + 1)] : [row];
		});
	}

	const itemsPaginated = $derived.by<Paginated<FileRow>>(() => {
		if (remotePage) {
			return { ...remotePage, data: flattenRows(remotePage.data) };
		}
		const totalItems = sortedFiles.length;
		const limit = pageSize ? Math.max(1, requestOptions.pagination?.limit ?? pageSize) : totalItems || 1;
		const totalPages = Math.max(1, Math.ceil(totalItems / limit));
		const currentPage = Math.min(totalPages, requestOptions.pagination?.page ?? 1);
		const start = (currentPage - 1) * limit;
		return {
			data: flattenRows(sortedFiles.slice(start, start + limit)),
			pagination: { currentPage, totalPages, totalItems, itemsPerPage: limit }
		};
	});

	function formatBytes(value: number) {
		return Number.isFinite(value) && value >= 0 ? (bytes.format(value, { unitSeparator: ' ' }) ?? '-') : '-';
	}

	async function handleDelete(file: WorkspaceFileEntry) {
		if (!onDelete) return;
		openConfirmDialog({
			title: m.common_remove_title({ resource: file.name }),
			message: m.workspace_delete_immediate_confirm({ name: file.name }),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: async () => {
					const operationResult1 = await tryCatch(
						(async () => {
							const result = await onDelete(file);
							toast.success(m.common_delete_success({ resource: file.name }), activityToastOptions(extractActivityId(result)));
							onRefresh();
						})()
					);
					if (operationResult1.error !== null) {
						const e = operationResult1.error;

						toast.error(e.message || m.common_delete_failed({ resource: file.name }));
					}
				}
			}
		});
	}

	async function handleDownload(file: WorkspaceFileEntry) {
		const operationResult2 = await tryCatch(
			(async () => {
				await onDownload?.(file);
			})()
		);
		if (operationResult2.error !== null) {
			const e = operationResult2.error;

			toast.error(e.message || m.common_failed());
		}
	}

	const columns = $derived([
		{ accessorKey: 'name', title: m.common_name(), sortable: !remoteRequest, cell: NameCell },
		{ accessorKey: 'size', title: m.common_size(), sortable: !remoteRequest, cell: SizeCell },
		{ accessorKey: 'modTime', title: m.common_created(), sortable: !remoteRequest, cell: CreatedCell }
	] satisfies ColumnSpec<FileRow>[]);

	const mobileFields = [
		{ id: 'size', label: m.common_size(), defaultVisible: true },
		{ id: 'modTime', label: m.common_created(), defaultVisible: false }
	];
</script>

{#snippet Disclosure(item: WorkspaceFileEntry)}
	{@const open = expanded.has(item.path)}
	<button
		type="button"
		class="inline-flex size-7 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
		aria-expanded={open}
		aria-label={open ? m.collapse_file_folder({ name: item.name }) : m.expand_file_folder({ name: item.name })}
		onclick={(event) => {
			event.stopPropagation();
			void toggleFolder(item);
		}}
	>
		{#if open}<ArrowDownIcon class="size-4" />{:else}<ArrowRightIcon class="size-4" />{/if}
	</button>
{/snippet}

{#snippet NameCell({ item }: { item: FileRow })}
	<div
		class="ms-(--file-row-indent) flex min-w-0 items-center gap-1"
		style:--file-row-indent={Math.min(item.depth, 12) * 18 + 'px'}
	>
		{#if loadFolder}
			{#if item.isDirectory}{@render Disclosure(item)}{:else}<span class="w-7 shrink-0"></span>{/if}
		{/if}
		<TableIdentityCell icon={item.isDirectory ? FolderOpenIcon : FileTextIcon}>
			<div class="flex items-center gap-2">
				{#if item.isDirectory}
					<ResourceNameLink hitArea="cell" onclick={() => onNavigate(item.path)}>
						{item.name}
					</ResourceNameLink>
				{:else if openFilesOnClick && onPreview}
					<ResourceNameLink hitArea="cell" onclick={() => onPreview?.(item)}>{item.name}</ResourceNameLink>
				{:else}
					<span class="font-medium">{item.name}</span>
				{/if}
				{#if item.isSymlink}
					<Tooltip.Provider>
						<Tooltip.Root>
							<Tooltip.Trigger>
								<span class="inline-flex items-center gap-1 text-xs">
									<ExternalLinkIcon class="size-3 text-primary" />
									{#if item.linkTarget === '(external)'}
										<span class="text-warning">(external)</span>
									{/if}
								</span>
							</Tooltip.Trigger>
							<Tooltip.Content>
								{#if item.linkTarget === '(external)'}
									<p>{m.volumes_symlink_external_tooltip()}</p>
								{:else if item.linkTarget}
									<p>{m.volumes_symlink_target_tooltip({ target: item.linkTarget })}</p>
								{:else}
									<p>{m.volumes_symlink_tooltip()}</p>
								{/if}
							</Tooltip.Content>
						</Tooltip.Root>
					</Tooltip.Provider>
				{/if}
			</div>
		</TableIdentityCell>
		{#if expanded.get(item.path)?.status === 'loading'}<span role="status" class="text-xs text-muted-foreground"
				>{m.common_loading()}</span
			>{/if}
	</div>
{/snippet}

{#snippet SizeCell({ item, value }: { item: WorkspaceFileEntry; value: unknown })}
	<span class="text-sm text-muted-foreground">
		{item.isDirectory ? '--' : formatBytes(Number(value))}
	</span>
{/snippet}

{#snippet CreatedCell({ value }: { value: unknown })}
	<span class="text-sm text-muted-foreground">
		{value ? formatDateTimeShort(String(value)) : '-'}
	</span>
{/snippet}

{#snippet RowActions({ item }: { item: WorkspaceFileEntry })}
	{#if onDelete || (!item.isDirectory && (onPreview || onDownload || onRestoreFromBackup))}
		<RowActionsMenu openMenuLabel={m.actions_for_name({ name: item.name })}>
			{#if !item.isDirectory}
				{#if onPreview}<DropdownMenu.Item onclick={() => onPreview?.(item)}>
						<EyeOnIcon class="size-4" />
						{m.common_view()}
					</DropdownMenu.Item>{/if}
				{#if onDownload}<DropdownMenu.Item onclick={() => handleDownload(item)}>
						<DownloadIcon class="size-4" />
						{m.templates_download()}
					</DropdownMenu.Item>{/if}
				{#if onRestoreFromBackup && !item.isSymlink}
					<DropdownMenu.Item onclick={() => onRestoreFromBackup(item)}>
						<RestartIcon class="size-4" />
						{m.restore_from_backup()}
					</DropdownMenu.Item>
				{/if}
				<DropdownMenu.Separator />
			{/if}
			{#if onDelete}
				<DropdownMenu.Item variant="destructive" onclick={() => handleDelete(item)}>
					<TrashIcon class="size-4" />
					{m.common_delete()}
				</DropdownMenu.Item>
			{/if}
		</RowActionsMenu>
	{/if}
{/snippet}

{#snippet MobileActions({ item }: { item: FileRow })}
	{#if loadFolder && item.isDirectory}{@render Disclosure(item)}{/if}
	{@render RowActions({ item })}
{/snippet}

{#snippet FileMobileCardSnippet({ item, mobileFieldVisibility }: { item: FileRow; mobileFieldVisibility: MobileFieldVisibility })}
	<div class="ms-(--file-row-indent)" style:--file-row-indent={Math.min(item.depth, 6) * 12 + 'px'}>
		<UniversalMobileCard
			{item}
			icon={{ component: item.isDirectory ? FolderOpenIcon : FileTextIcon }}
			title={(item) => item.name}
			fields={[
				{
					label: m.common_size(),
					getValue: (item) => (item.isDirectory ? '--' : formatBytes(item.size)),
					icon: EyeOnIcon,
					iconVariant: 'gray',
					show: mobileFieldVisibility['size'] ?? true
				}
			]}
			footer={{
				label: m.common_created(),
				getValue: (item) => (item.modTime ? formatDateTimeShort(item.modTime) : '-'),
				icon: ClockIcon || 'div'
			}}
			rowActions={MobileActions}
			onclick={() => {
				if (item.isDirectory) onNavigate(item.path);
				else if (openFilesOnClick) onPreview?.(item);
			}}
		/>
	</div>
{/snippet}

<div
	class={`overflow-hidden ${
		minimal ? 'file-browser-table--minimal' : 'file-browser-table--card rounded-lg border bg-card shadow-sm'
	}`}
>
	<ArcaneTable
		contract="files"
		{persistKey}
		items={itemsPaginated}
		pageItemCount={itemsPaginated.data.filter((file) => file.depth === 0).length}
		bind:requestOptions={
			() => remoteRequest ?? requestOptions,
			(next) => {
				if (remoteRequest) remoteRequest = next;
				else requestOptions = next;
			}
		}
		bind:mobileFieldVisibility
		{columns}
		{mobileFields}
		rowActions={RowActions}
		mobileCard={FileMobileCardSnippet}
		unstyled
		withoutPagination={!pageSize && !remoteRequest}
		withoutSearch={!remoteRequest}
		selectionDisabled
	/>
</div>

<style>
	:global(.file-browser-table--card thead tr) {
		background-color: color-mix(in oklch, var(--muted) 30%, transparent);
	}

	:global(.file-browser-table--card tbody tr) {
		cursor: default;
		border: 0;
		transition:
			background-color 150ms ease,
			border-color 150ms ease,
			color 150ms ease;
	}

	:global(.file-browser-table--card tbody tr:hover) {
		background-color: color-mix(in oklch, var(--muted) 50%, transparent);
	}

	:global(.file-browser-table--card td) {
		padding-top: 0.5rem;
		padding-bottom: 0.5rem;
	}

	:global(.file-browser-table--minimal thead tr) {
		background-color: transparent;
	}

	:global(.file-browser-table--minimal tbody tr) {
		border-bottom: 1px solid color-mix(in oklch, var(--border) 40%, transparent);
	}

	:global(.file-browser-table--minimal tbody tr:hover) {
		background-color: transparent;
	}

	:global(.file-browser-table--minimal th) {
		color: color-mix(in oklch, var(--muted-foreground) 80%, transparent);
		font-size: 11px;
		font-weight: 500;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}

	:global(.file-browser-table--minimal td) {
		padding-top: 0.625rem;
		padding-bottom: 0.625rem;
	}
</style>
