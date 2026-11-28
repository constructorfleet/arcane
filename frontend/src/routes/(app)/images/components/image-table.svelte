<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import UniversalMobileCard from '#lib/components/arcane-table/cards/universal-mobile-card.svelte';
	import DigestCell from '#lib/components/arcane-table/cells/digest-cell.svelte';
	import DetailLinksMenu from '#lib/components/arcane-table/detail-links-menu.svelte';
	import type { ColumnSpec, MobileFieldVisibility, BulkAction } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { HardenedImageBadge } from '#lib/components/badges/index.js';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import ImageReleaseNotesDialog from '#lib/components/dialogs/image-release-notes-dialog.svelte';
	import ImageUpdateItem from '#lib/components/image-update-item.svelte';
	import { EmptyState } from '#lib/components/states/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import VulnerabilityScanItem from '#lib/components/vulnerability/vulnerability-scan-item.svelte';
	import {
		DownloadIcon,
		TrashIcon,
		InspectIcon,
		ImagesIcon,
		VolumesIcon,
		ClockIcon,
		SearchIcon,
		ShieldCheckIcon,
		ContainersIcon,
		TagIcon,
		AlertIcon,
		RefreshIcon,
		UploadIcon,
		FileTextIcon,
		LayersIcon,
		ServicesIcon,
		OverviewIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { imageService } from '#lib/services/image-service.js';
	import { vulnerabilityService } from '#lib/services/vulnerability-service.js';
	import { activityStore } from '#lib/stores/activity.store.svelte.js';
	import { environmentStore } from '#lib/stores/environment.store.svelte.js';
	import { featureStore } from '#lib/stores/features.store.svelte.js';
	import type { ImageListResponse, ImageSummary } from '#lib/types/image.js';
	import { GLOBAL_SCOPE } from '#lib/types/role.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import type { VulnerabilityScanSummary } from '#lib/types/vulnerability.js';
	import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { bulkConfirmAndRun } from '#lib/utils/bulk-actions.js';
	import { type EnvironmentPage, type EnvironmentRow, hasShownPermission } from '#lib/utils/environments.js';
	import { bytes, formatDate, formatDateTimeShort, formatRelativeTime, truncateString } from '#lib/utils/formatting.js';
	import { hardenedImageDisplay, hardenedSupportSummary } from '#lib/utils/hardened-images.js';
	import { inUseImageTargets } from '#lib/utils/image-scan.js';
	import { blockedUpdateTitle } from '#lib/utils/image-updates.js';
	import { resourceTableHref } from '#lib/utils/resource-navigation.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { toastVulnerabilityScanStatus } from '#lib/utils/vulnerability.js';

	import { imageActionTargets, type ImageActionTarget } from '../image-table.helpers.js';
	import ImagePushDialog from './image-push-dialog.svelte';
	import ImageTagDialog from './image-tag-dialog.svelte';

	type ImageRow = EnvironmentRow<ImageSummary>;

	let {
		images,
		selectedIds = $bindable(),
		requestOptions = $bindable(),
		onRetry,
		refreshError,
		scope,
		repositoryLibrary = false
	}: {
		repositoryLibrary?: boolean;
		scope: string;
		images: EnvironmentPage<ImageListResponse>;
		selectedIds: string[];
		requestOptions: SearchPaginationSortRequest;
		onRetry: () => Promise<unknown>;
		refreshError?: unknown;
	} = $props();

	const queryClient = useQueryClient();

	const isLoading = $state({
		removing: false,
		checking: false
	});

	const vulnerabilityManagementEnabled = $derived(
		environmentStore.shown.some((env) => featureStore.isEnabled('vulnerabilityManagement', env.id))
	);
	const canDeleteImage = $derived(hasShownPermission('images:delete'));
	const canPullImage = $derived(hasShownPermission('images:pull'));
	const canTagImage = $derived(hasShownPermission('images:tag'));
	const canPatchImage = $derived(hasShownPermission('images:patch'));
	const canReadImage = $derived(hasShownPermission('images:read'));

	const canViewEvents = $derived(hasPermission('events:list', GLOBAL_SCOPE));

	function imageHref(item: ImageRow | ImageActionTarget, tab?: string) {
		const copy = item.repositoryGroup?.copies.find((entry) => hasPermission('images:read', entry.environmentId));
		const params = new URLSearchParams({ env: copy?.environmentId ?? item.environmentId });
		if (item.repo && item.repo !== '<none>') params.set('repo', item.repo);
		if (tab) params.set('tab', tab);
		return resourceTableHref(
			`${resolve('/(app)/images/[imageId]', { imageId: copy?.id ?? item.id })}?${params}`,
			requestOptions.pagination?.page
		);
	}

	function updateErrorHref(item: ImageRow) {
		if (!canViewEvents) return null;
		const ref = item.repositoryGroup
			? item.repositoryGroup.checkErrorRef
			: item.updateInfo?.error && item.repo && item.repo !== '<none>' && item.tag && item.tag !== '<none>'
				? `${item.repo}:${item.tag}`
				: null;
		if (!ref) return null;
		const params = new URLSearchParams({ imageUpdateRef: ref });
		return resourceTableHref(`${resolve('/(app)/events')}?${params}`, requestOptions.pagination?.page);
	}

	let tagDialogImage = $state<ImageActionTarget | null>(null);
	let pushDialogImage = $state<ImageActionTarget | null>(null);
	let releaseNotesImage = $state<{ environmentId: string; imageRef: string } | null>(null);

	function invalidateImages() {
		return queryClient.invalidateQueries({ queryKey: queryKeys.images.listPrefix(scope) });
	}

	function handleDeleteSelected(ids: string[]) {
		bulkConfirmAndRun({
			ids,
			title: m.images_remove_selected_title({ count: ids.length }),
			message: m.images_remove_selected_message({ count: ids.length }),
			confirmLabel: m.common_remove(),
			destructive: true,
			checkboxes: [{ id: 'force', label: m.images_remove_force_label(), initialState: false }],
			runInEnvironment: (id, environmentId, checkboxStates) =>
				imageService.deleteImage(id, { force: !!checkboxStates['force'] }, environmentId),
			messages: {
				success: (count) => (count === 1 ? m.image_removed_successfully() : m.images_remove_success_many({ count })),
				partial: (success, total, failed) => m.common_bulk_remove_partial({ success, total, failed, resource: m.images() }),
				failure: () => (ids.length === 1 ? m.failed_to_remove_image() : m.images_remove_failed_many({ count: ids.length }))
			},
			setLoading: (loading) => (isLoading.removing = loading),
			onComplete: async (result) => {
				if (result.success > 0) await invalidateImages();
			},
			clearSelection: () => (selectedIds = []),
			sequential: true
		});
	}

	async function deleteImage(id: string, environmentId: string) {
		openConfirmDialog({
			title: m.common_remove_title({ resource: m.resource_image() }),
			message: m.images_remove_message(),
			checkboxes: [
				{
					id: 'force',
					label: m.images_remove_force_label(),
					initialState: false
				}
			],
			confirm: {
				label: m.common_remove(),
				destructive: true,
				action: async (checkboxStates) => {
					const force = !!checkboxStates['force'];
					isLoading.removing = true;

					const result = await tryCatch(imageService.deleteImage(id, { force }, environmentId));
					await handleApiResultWithCallbacks({
						result,
						message: m.failed_to_remove_image(),
						setLoadingState: () => {},
						onSuccess: async (data) => {
							toast.success(m.image_removed_successfully(), activityToastOptions(extractActivityId(data)));
							await invalidateImages();
						}
					});

					isLoading.removing = false;
				}
			}
		});
	}
	async function recheckImage(item: ImageActionTarget) {
		if (isLoading.checking) return;
		isLoading.checking = true;
		const result = await tryCatch(imageService.checkImageUpdateByID(item.id, item.environmentId));
		await handleApiResultWithCallbacks({
			result,
			message: m.images_update_check_failed(),
			setLoadingState: (value) => (isLoading.checking = value),
			onSuccess: async (data) => {
				const options = activityToastOptions(extractActivityId(data));
				if (data.error) toast.error(m.image_update_check_failed_title(), options);
				else toast.success(m.images_update_check_completed(), options);
				await invalidateImages();
			}
		});
	}

	async function handleInlineImagePull(repoTag: string, environmentId: string) {
		if (!repoTag || repoTag === '<none>:<none>') {
			toast.error(m.images_pull_no_tag());
			return;
		}

		const result = await tryCatch(imageService.pullImage(repoTag, undefined, undefined, environmentId));
		await handleApiResultWithCallbacks({
			result,
			message: m.images_pull_failed(),
			setLoadingState: () => {},
			onSuccess: async (data) => {
				toast.success(m.images_pull_success({ repoTag }), activityToastOptions(extractActivityId(data)));
				await invalidateImages();
			}
		});
	}

	function canScanOn(environmentId: string) {
		return (
			featureStore.isEnabled('vulnerabilityManagement', environmentId) && hasPermission('vulnerabilities:scan', environmentId)
		);
	}

	async function handleInlineVulnerabilityScan(imageId: string, environmentId: string) {
		if (!canScanOn(environmentId)) return;
		const result = await tryCatch(vulnerabilityService.scanImage(imageId, environmentId));
		await handleApiResultWithCallbacks({
			result,
			message: m.vuln_scan_failed(),
			setLoadingState: () => {},
			onSuccess: async (data) => {
				toastVulnerabilityScanStatus(data, { includeStarted: true });
				await invalidateImages();
			}
		});
	}

	onMount(() => {
		let previous: string | undefined;
		return activityStore.subscribeActivities((activities) => {
			const scans = activities
				.filter(({ type, status }) => type === 'vulnerability_scan' && (status === 'success' || status === 'failed'))
				.map(({ id, status, updatedAt }) => `${id}:${status}:${updatedAt}`)
				.sort()
				.join('|');
			if (previous !== undefined && scans !== previous) void invalidateImages();
			previous = scans;
		});
	});

	async function handleExportImage(imageId: string, environmentId: string) {
		const url = await imageService.getImageExportUrl(imageId, environmentId);
		window.open(url, '_blank', 'noopener,noreferrer');
	}

	async function handleInlineImagePatch(imageId: string, environmentId: string) {
		const result = await tryCatch(imageService.patchImage(imageId, undefined, environmentId));
		await handleApiResultWithCallbacks({
			result,
			message: m.images_patch_failed(),
			setLoadingState: () => {},
			onSuccess: async (data) => {
				toast.info(m.images_patch_started({ patchedRef: data.patchedRef }), activityToastOptions(data.activityId));
			}
		});
	}

	async function handleVulnerabilityScanChanged(newScanSummary: VulnerabilityScanSummary) {
		if (newScanSummary.status === 'completed' || newScanSummary.status === 'failed') {
			await invalidateImages();
		}
	}

	const allColumns = $derived([
		{ accessorKey: 'id', title: m.common_id(), hidden: true },
		{ accessorKey: 'repo', title: m.common_image(), sortable: true, cell: RepoCell, width: 'max', truncate: false },
		{ accessorKey: 'platform', title: m.platform(), cell: PlatformCell },
		{
			accessorKey: 'inUse',
			title: m.common_usage(),
			sortable: true,
			cell: StatusCell
		},
		{ accessorKey: 'size', title: m.common_size(), sortable: true, cell: SizeCell, align: 'right' },
		{
			id: 'updates',
			accessorFn: (row) => {
				if (!row.repoDigests || row.repoDigests.length === 0) return 'local';
				if (row.updateInfo?.hasUpdate) return 'has_update';
				if (row.updateInfo?.updateType === 'local') return 'local';
				if (row.repositoryGroup?.checkErrorRef || row.updateInfo?.error) return 'error';
				if (row.updateInfo) return 'up_to_date';
				return 'unknown';
			},
			title: m.updates(),
			class: 'min-w-table-update',
			cell: UpdatesCell
		},
		{ id: 'digest', title: m.images_attestations_digest(), hidden: true, cell: ArtifactDigestCell },
		{ id: 'usedBy', title: m.images_used_by(), hidden: true, cell: UsedByCell },
		{
			id: 'vulnerabilities',
			accessorFn: (row) => {
				if (!row.vulnerabilityScan) return 'not_scanned';
				if (row.vulnerabilityScan.status === 'failed') return 'error';
				if (row.vulnerabilityScan.status === 'completed') {
					const total = row.vulnerabilityScan.summary?.total ?? 0;
					const critical = row.vulnerabilityScan.summary?.critical ?? 0;
					const high = row.vulnerabilityScan.summary?.high ?? 0;
					if (critical > 0) return 'critical';
					if (high > 0) return 'high';
					if (total > 0) return 'has_vulnerabilities';
					return 'clean';
				}
				return 'scanning';
			},
			title: m.vuln_title(),
			sortable: true,
			class: 'min-w-table-security',
			cell: VulnerabilitiesCell,
			align: 'center'
		},
		{
			id: 'hardened',
			accessorFn: (row) => row.hardened?.supportStatus ?? 'none',
			title: m.end_of_life(),
			hidden: true,
			cell: HardenedCell
		},
		{ accessorKey: 'created', title: m.common_created(), hidden: true, sortable: true, cell: CreatedCell }
	] satisfies ColumnSpec<ImageRow>[]);

	const columns = $derived(allColumns.filter((column) => vulnerabilityManagementEnabled || column.id !== 'vulnerabilities'));

	const allMobileFields = [
		{ id: 'id', label: m.common_id(), defaultVisible: false },
		{ id: 'platform', label: m.platform(), defaultVisible: true },
		{ id: 'usedBy', label: m.images_used_by(), defaultVisible: false },
		{ id: 'inUse', label: m.common_status(), defaultVisible: true },
		{ id: 'updates', label: m.updates(), defaultVisible: true },
		{ id: 'vulnerabilities', label: m.vuln_title(), defaultVisible: true },
		{ id: 'hardened', label: m.docker_hardened_image(), defaultVisible: false },
		{ id: 'size', label: m.common_size(), defaultVisible: true },
		{ id: 'created', label: m.common_created(), defaultVisible: false }
	];

	const mobileFields = $derived(
		allMobileFields.filter((field) => vulnerabilityManagementEnabled || field.id !== 'vulnerabilities')
	);

	const bulkActions = $derived.by<BulkAction[]>(() => [
		{
			id: 'remove',
			label: m.common_remove_selected_count({ count: selectedIds?.length ?? 0 }),
			action: 'remove',
			onclick: handleDeleteSelected,
			loading: isLoading.removing,
			disabled: !canDeleteImage || isLoading.removing,
			icon: TrashIcon
		}
	]);

	let mobileFieldVisibility = $state<Record<string, boolean>>({});
</script>

{#snippet RepoCell({ item }: { item: ImageRow })}
	<div class="flex min-w-max flex-col items-start gap-1">
		{#if item.repo && item.repo !== '<none>'}
			<ResourceNameLink class="w-full max-w-full flex-nowrap whitespace-nowrap" href={imageHref(item)} hitArea="cell"
				><TableIdentityCell icon={ImagesIcon} kind="image"><span class="whitespace-nowrap">{item.repo}</span></TableIdentityCell
				></ResourceNameLink
			>
		{:else}
			<TableIdentityCell icon={ImagesIcon} kind="image"
				><span class="text-muted-foreground italic">{m.images_untagged()}</span></TableIdentityCell
			>
		{/if}
		{#if item.hardened}
			<HardenedImageBadge info={item.hardened} />
		{/if}
		<div class="flex max-w-full min-w-0 flex-nowrap items-center gap-1 overflow-hidden">{@render TagCell({ item })}</div>
	</div>
{/snippet}

{#snippet HardenedCell({ item }: { item: ImageRow })}
	{#if item.hardened?.endOfLifeDate}
		<div class="flex flex-col">
			<span class="whitespace-nowrap">{formatDate(item.hardened.endOfLifeDate, { timeZone: 'UTC' })}</span>
			<span class="text-xs whitespace-nowrap text-muted-foreground">{hardenedSupportSummary(item.hardened)}</span>
		</div>
	{:else}
		<span class="text-muted-foreground">—</span>
	{/if}
{/snippet}

{#snippet TagCell({ item }: { item: ImageRow })}
	{@const artifactDigest = item.repositoryGroup?.digests?.[0] ?? item.repoDigests?.[0]?.split('@').pop() ?? item.id}
	{#if item.repositoryGroup}
		<div class="flex min-w-0 flex-nowrap items-center gap-1.5 overflow-hidden">
			{#if item.tag !== '<none>'}
				<Badge variant="outline" mono class="max-w-full shrink-0 whitespace-nowrap"
					><span class="truncate">{item.tag}</span></Badge
				>
			{/if}
			{#if (item.repoTags?.length ?? 0) > 1}
				<Badge variant="gray" class="shrink-0 whitespace-nowrap" title={item.repoTags.join(', ')}
					>+{item.repoTags.length - 1}</Badge
				>
			{/if}
		</div>
	{:else if item.repoTags && item.repoTags.length > 0 && item.repoTags[0] !== '<none>:<none>'}
		<div class="flex min-w-0 flex-nowrap gap-1.5 overflow-hidden">
			{#each item.repoTags.slice(0, 2) as repoTag, tagIndex (`${repoTag}-${tagIndex}`)}
				<Badge variant="outline" mono class="max-w-full shrink-0 whitespace-nowrap"
					><span class="truncate">{repoTag.split(':').pop() || repoTag}</span></Badge
				>
			{/each}
			{#if item.repoTags.length > 2}<Badge variant="gray" class="shrink-0 whitespace-nowrap">+{item.repoTags.length - 2}</Badge
				>{/if}
		</div>
	{:else if item.pinnedReferences && item.pinnedReferences.length > 0 && item.pinnedReferences[0]}
		<div class="flex min-w-0 flex-nowrap items-center gap-1.5 overflow-hidden">
			{#each item.pinnedReferences.slice(0, 2) as pin, pinIndex (`${pin}-${pinIndex}`)}
				{@const digestAt = pin.indexOf('@')}
				{@const pinName = digestAt === -1 ? pin : pin.slice(0, digestAt)}
				{@const tagAt = pinName.lastIndexOf(':')}
				<div class="flex max-w-full min-w-0 flex-nowrap items-center gap-1.5 overflow-hidden">
					{#if tagAt > pinName.lastIndexOf('/')}
						<Badge variant="outline" mono class="max-w-full shrink-0 whitespace-nowrap"
							><span class="truncate">{pinName.slice(tagAt + 1)}</span></Badge
						>
					{/if}
					{#if tagAt <= pinName.lastIndexOf('/')}<span class="text-xs text-muted-foreground">{m.images_untagged()}</span>{/if}
				</div>
			{/each}
			{#if item.pinnedReferences.length > 2}<Badge variant="gray" class="shrink-0 whitespace-nowrap"
					>+{item.pinnedReferences.length - 2}</Badge
				>{/if}
		</div>
	{:else if item.tag && item.tag !== '<none>'}
		<Badge variant="outline" mono class="max-w-full whitespace-nowrap"><span class="truncate">{item.tag}</span></Badge>
	{:else}
		<span class="text-muted-foreground italic">{m.images_untagged()}</span>
	{/if}
	<Badge variant="outline" mono title={artifactDigest} class="max-w-full shrink-0 whitespace-nowrap"
		><span class="truncate">{truncateString(artifactDigest, 22)}</span></Badge
	>
{/snippet}

{#snippet PlatformCell({ item }: { item: ImageRow })}<span class="font-mono text-xs">{item.platform ?? m.common_unknown()}</span
	>{/snippet}
{#snippet ArtifactDigestCell({ item }: { item: ImageRow })}<DigestCell
		value={item.repositoryGroup?.digests?.[0] ?? item.repoDigests?.[0] ?? item.id}
	/>{/snippet}
{#snippet CreatedCell({ item }: { item: ImageRow })}<span
		title={formatDateTimeShort(Temporal.Instant.fromEpochMilliseconds(item.created * 1000))}
		>{formatRelativeTime(Temporal.Instant.fromEpochMilliseconds(item.created * 1000))}</span
	>{/snippet}
{#snippet SizeCell({ item }: { item: ImageRow })}
	{bytes.format(Number(item.size ?? 0), { unitSeparator: ' ' })}
{/snippet}

{#snippet StatusCell({ item }: { item: ImageRow })}
	<span class="tabular-nums">{item.runningContainers ?? m.common_unknown()}</span>
{/snippet}

{#snippet UsedByCell({ item }: { item: ImageRow })}
	{#if typeof item.runningContainers !== 'number'}<span class="text-muted-foreground">{m.common_unavailable()}</span>{:else}<div
			class="flex max-w-56 flex-col gap-1"
		>
			{#each (item.usedBy ?? []).slice(0, 2) as usage, index (index)}<span class="truncate text-sm" title={usage.name}
					>{usage.name}</span
				>{/each}{#if (item.usedBy?.length ?? 0) > 2}<span class="text-xs text-muted-foreground"
					>+{(item.usedBy?.length ?? 0) - 2}</span
				>{/if}{#if !item.usedBy?.length}—{/if}
		</div>{/if}
{/snippet}
{#snippet UpdatesCell({ item }: { item: ImageRow })}
	{@const errorHref = updateErrorHref(item)}
	<div class="flex min-w-0 items-center">
		{#if errorHref}
			<Tooltip.Provider>
				<Tooltip.Root>
					<Tooltip.Trigger>
						{#snippet child({ props })}
							<a
								{...props}
								href={errorHref}
								aria-label={m.image_update_check_failed_title()}
								class="touch-hit relative inline-flex p-1 text-destructive hover:text-destructive/80"
							>
								<AlertIcon class="size-4" aria-hidden="true" />
							</a>
						{/snippet}
					</Tooltip.Trigger>
					<Tooltip.Content>{m.image_update_check_failed_title()}</Tooltip.Content>
				</Tooltip.Root>
			</Tooltip.Provider>
		{/if}
		{#if item.repositoryGroup}
			{#if item.updateInfo?.hasUpdate}
				<Badge variant="blue">{m.images_has_updates()}</Badge>
			{:else if !errorHref}
				{#if item.updateInfo?.updateType === 'local'}
					<span class="text-muted-foreground">{m.image_update_local_title()}</span>
				{:else if item.updateInfo && !item.updateInfo.error}
					<span class="text-muted-foreground">{m.images_no_updates()}</span>
				{:else}
					<span class="text-muted-foreground">—</span>
				{/if}
			{/if}
		{:else if !errorHref || item.updateInfo?.hasUpdate}
			<ImageUpdateItem
				updateInfo={errorHref && item.updateInfo ? { ...item.updateInfo, error: undefined } : item.updateInfo}
				imageId={item.id}
				environmentId={item.environmentId}
				repo={item.repo}
				tag={item.tag}
				isLocal={!item.repoDigests || item.repoDigests.length === 0}
				onUpdated={invalidateImages}
			/>
		{/if}
	</div>
{/snippet}

{#snippet VulnerabilitiesCell({ item }: { item: ImageRow })}
	{#if featureStore.isEnabled('vulnerabilityManagement', item.environmentId)}
		<div class="flex max-w-full min-w-0 items-center justify-center">
			<VulnerabilityScanItem
				scanSummary={item.vulnerabilityScan}
				imageId={item.id}
				environmentId={item.environmentId}
				onScanned={handleVulnerabilityScanChanged}
			/>
		</div>
	{/if}
{/snippet}

{#snippet MobileTagsValue(item: ImageRow)}
	{#if item.repositoryGroup}
		{@render TagCell({ item })}
	{:else if item.repoTags && item.repoTags.length > 0 && item.repoTags[0] !== '<none>:<none>'}
		<span class="font-mono text-xs">{item.repoTags.map((rt) => rt.split(':').pop() || rt).join(', ')}</span>
	{:else if item.pinnedReferences && item.pinnedReferences.length > 0}
		<span class="font-mono text-xs break-all whitespace-normal select-all">
			{item.pinnedReferences[0]}
			{#if item.pinnedReferences.length > 1}
				<span class="ml-1 font-sans text-muted-foreground">+{item.pinnedReferences.length - 1}</span>
			{/if}
		</span>
	{:else if item.tag && item.tag !== '<none>'}
		<span class="font-mono text-xs">{item.tag}</span>
	{:else}
		<span class="text-muted-foreground italic">{m.images_untagged()}</span>
	{/if}
{/snippet}

{#snippet MobileUpdatesValue(item: ImageRow)}
	{@render UpdatesCell({ item })}
{/snippet}

{#snippet MobileVulnerabilitiesValue(item: ImageRow)}
	{@render VulnerabilitiesCell({ item })}
{/snippet}

{#snippet ImageMobileCardSnippet({
	item,
	mobileFieldVisibility
}: {
	item: ImageRow;
	mobileFieldVisibility: MobileFieldVisibility;
})}
	<UniversalMobileCard
		{item}
		icon={(item) => ({
			component: ImagesIcon,
			variant: item.inUse ? 'emerald' : 'amber'
		})}
		title={(item) => {
			if (item.repo && item.repo !== '<none>') return item.repo;
			if (item.pinnedReferences && item.pinnedReferences.length > 0 && item.pinnedReferences[0]) {
				return item.pinnedReferences[0];
			}
			return m.images_untagged();
		}}
		subtitle={(item) => ((mobileFieldVisibility['id'] ?? false) ? item.id : null)}
		badges={[
			(item: ImageRow) =>
				mobileFieldVisibility['inUse'] === false
					? null
					: { variant: 'gray' as const, text: `${m.common_usage()}: ${item.runningContainers ?? m.common_unknown()}` },
			(item: ImageRow) => {
				if (!(mobileFieldVisibility['hardened'] ?? false) || !item.hardened) return null;
				const display = hardenedImageDisplay(item.hardened);
				return { variant: display.variant, text: display.label };
			},
			(item: ImageRow) => {
				if (!(mobileFieldVisibility['updates'] ?? true)) return null;
				if (!item.repoDigests || item.repoDigests.length === 0) {
					return { variant: 'gray' as const, text: m.image_update_local_title() };
				}
				if (blockedUpdateTitle(item.updateInfo)) return { variant: 'amber' as const, text: m.blocked() };
				if (item.updateInfo?.hasUpdate) return { variant: 'blue' as const, text: m.images_has_updates() };
				if (item.updateInfo?.updateType === 'local') return { variant: 'gray' as const, text: m.image_update_local_title() };
				if (item.updateInfo?.error) return { variant: 'red' as const, text: m.common_error() };
				if (item.updateInfo) return { variant: 'green' as const, text: m.images_no_updates() };
				return { variant: 'gray' as const, text: m.common_unknown() };
			}
		]}
		fields={[
			{
				label: m.images_used_by(),
				getValue: (item: ImageRow) =>
					typeof item.runningContainers !== 'number'
						? m.common_unavailable()
						: (item.usedBy ?? [])
								.slice(0, 2)
								.map((usage) => usage.name)
								.join(', ') + ((item.usedBy?.length ?? 0) > 2 ? ` +${(item.usedBy?.length ?? 0) - 2}` : ''),
				show: mobileFieldVisibility['usedBy'] ?? false
			},
			{
				label: m.platform(),
				getValue: (item: ImageRow) => item.platform ?? m.common_unknown(),
				show: mobileFieldVisibility['platform'] ?? true
			},
			{
				label: m.common_size(),
				getValue: (item: ImageRow) => bytes.format(Number(item.size ?? 0), { unitSeparator: ' ' }),
				icon: VolumesIcon,
				iconVariant: 'blue' as const,
				show: mobileFieldVisibility['size'] ?? true
			},
			{
				label: m.common_tags(),
				getValue: (item: ImageRow) => item,
				type: 'component',
				component: MobileTagsValue,
				icon: ImagesIcon,
				iconVariant: 'purple' as const,
				show: mobileFieldVisibility['repoTags'] ?? true
			},
			{
				label: m.updates(),
				getValue: (item: ImageRow) => (item.repositoryGroup ? item : null),
				type: 'component',
				component: MobileUpdatesValue,
				show: repositoryLibrary
			},
			{
				label: m.vuln_title(),
				getValue: (item: ImageRow) => (item.repositoryGroup ? item : null),
				type: 'component',
				component: MobileVulnerabilitiesValue,
				show: repositoryLibrary && vulnerabilityManagementEnabled
			}
		]}
		footer={(mobileFieldVisibility['created'] ?? false)
			? {
					label: m.common_created(),
					getValue: (item) => formatDateTimeShort(Temporal.Instant.fromEpochMilliseconds(Number(item.created || 0) * 1000)),
					icon: ClockIcon
				}
			: undefined}
		rowActions={RowActions}
		href={imageHref}
	/>
{/snippet}

{#snippet ImageActions(item: ImageActionTarget, targets: ImageActionTarget[])}
	{@const envId = item.environmentId}
	{@const releaseTag = item.repoTags.find((tag) => tag !== '<none>:<none>')}
	{#snippet releaseNotes()}
		<DropdownMenu.Item onclick={() => (releaseNotesImage = { environmentId: envId, imageRef: releaseTag! })}>
			<FileTextIcon class="size-4" />{m.image_update_release_notes_button()}
		</DropdownMenu.Item>
	{/snippet}
	<DetailLinksMenu
		href={imageHref(item)}
		details={releaseTag && hasPermission('image-updates:read', envId) ? releaseNotes : undefined}
		tabs={[
			{ value: 'overview', label: m.common_overview(), icon: OverviewIcon, visible: hasPermission('images:read', envId) },
			{
				value: 'containers',
				label: m.containers(),
				icon: ContainersIcon,
				related: true,
				visible: hasPermission('images:read', envId)
			},
			{ value: 'services', label: m.services(), icon: ServicesIcon, related: true, visible: hasPermission('images:read', envId) },
			{ value: 'history', label: m.images_history_title(), icon: LayersIcon, visible: hasPermission('images:read', envId) },
			{
				value: 'attestations',
				label: m.images_attestations_title(),
				icon: InspectIcon,
				visible: hasPermission('images:read', envId)
			},
			{
				value: 'hardened',
				label: m.docker_hardened_image(),
				icon: ShieldCheckIcon,
				visible: item.hardened && hasPermission('images:read', envId)
			},
			{
				value: 'vulnerabilities',
				label: m.vuln_title(),
				icon: ShieldCheckIcon,
				visible:
					item.inUse &&
					featureStore.isEnabled('vulnerabilityManagement', envId) &&
					hasPermission('images:read', envId) &&
					hasPermission('vulnerabilities:read', envId)
			}
		]}
	/>
	{#if hasPermission('image-updates:check', envId)}
		<DropdownMenu.Item onclick={() => recheckImage(item)} disabled={isLoading.checking}
			><RefreshIcon class="size-4" />{m.image_update_recheck_button()}</DropdownMenu.Item
		>
	{/if}
	{#if canPullImage || canScanOn(envId) || canTagImage || canReadImage || hasPermission('images:push', envId)}
		<DropdownMenu.Separator />
	{/if}

	{#if canTagImage && hasPermission('images:tag', envId)}
		<DropdownMenu.Item onclick={() => (tagDialogImage = item)}>
			<TagIcon class="size-4" />
			{m.images_tag_image()}
		</DropdownMenu.Item>
	{/if}

	{#if hasPermission('images:push', envId)}
		<DropdownMenu.Item onclick={() => (pushDialogImage = item)}>
			<UploadIcon class="size-4" />{m.push_image()}
		</DropdownMenu.Item>
	{/if}

	{#if canReadImage && hasPermission('images:read', envId)}
		<DropdownMenu.Item onclick={() => handleExportImage(item.id, envId)}>
			<DownloadIcon class="size-4" />
			{m.images_export()}
		</DropdownMenu.Item>
	{/if}

	{@const usableTags = item.repoTags?.filter((tag) => tag !== '<none>:<none>') ?? []}
	<!-- Prefer a real tag: a digest name kept beside it would pull the old pinned image. -->
	{@const usableTag = usableTags.find((tag) => !tag.includes('@')) ?? usableTags[0]}
	{#if canPullImage && hasPermission('images:pull', envId)}
		<DropdownMenu.Item onclick={() => handleInlineImagePull(usableTag || '', envId)} disabled={!usableTag}>
			<DownloadIcon class="size-4" />
			{m.pull()}
		</DropdownMenu.Item>
	{/if}

	{#if targets.some((target) => canScanOn(target.environmentId))}
		<DropdownMenu.Item
			onclick={() =>
				Promise.all(
					targets
						.filter((target) => canScanOn(target.environmentId))
						.map((target) => handleInlineVulnerabilityScan(target.id, target.environmentId))
				)}
		>
			<SearchIcon class="size-4" />
			{m.vuln_scan()}
		</DropdownMenu.Item>
	{/if}

	{#if canPatchImage && hasPermission('images:patch', envId)}
		{@const imageIsLocal = item.repoDigests?.length === 0}
		<DropdownMenu.Item onclick={() => handleInlineImagePatch(item.id, envId)} disabled={imageIsLocal || !usableTag}>
			<ShieldCheckIcon class="size-4" />
			<div class="flex flex-col items-start">
				<span>{m.images_patch()}</span>
				{#if imageIsLocal}
					<span class="text-xs text-muted-foreground">{m.security_local_image_unpatchable()}</span>
				{/if}
			</div>
		</DropdownMenu.Item>
	{/if}

	{#if canDeleteImage && hasPermission('images:delete', envId)}
		<DropdownMenu.Separator />

		<DropdownMenu.Item variant="destructive" onclick={() => deleteImage(item.id, envId)} disabled={isLoading.removing}>
			{#if isLoading.removing}
				<Spinner class="size-4" />
			{:else}
				<TrashIcon class="size-4" />
			{/if}
			{m.common_remove()}
		</DropdownMenu.Item>
	{/if}
{/snippet}

{#snippet RowActions({ item }: { item: ImageRow })}
	{@const copies = imageActionTargets(item)}
	{@const targets = inUseImageTargets(copies)}
	{@const primary = targets[0] ?? copies[0]}
	{@const errorHref = updateErrorHref(item)}
	<RowActionsMenu name={item.repo && item.repo !== '<none>' ? item.repo : item.id}>
		{#if errorHref}<DropdownMenu.Item onclick={() => goto(errorHref)}
				><AlertIcon class="size-4" />{m.view_errors()}</DropdownMenu.Item
			>{/if}
		{#if primary}{@render ImageActions(primary, targets)}{/if}
	</RowActionsMenu>
{/snippet}

<ArcaneTable
	contract="images"
	persistKey={repositoryLibrary ? 'arcane-image-table' : 'arcane-image-agent-scoped-table'}
	selectionDisabled={repositoryLibrary}
	items={images}
	bind:requestOptions
	bind:selectedIds
	bind:mobileFieldVisibility
	{bulkActions}
	{onRetry}
	{refreshError}
	{columns}
	{mobileFields}
	rowActions={RowActions}
	mobileCard={ImageMobileCardSnippet}
>
	{#snippet emptyState()}
		<EmptyState icon={ImagesIcon} title={m.no_images_yet()} description={m.pull_or_build_image_to_start()} />
	{/snippet}
</ArcaneTable>

{#if tagDialogImage}
	<ImageTagDialog
		open={!!tagDialogImage}
		imageId={tagDialogImage.id}
		environmentId={tagDialogImage.environmentId}
		defaultRepository={tagDialogImage.repo !== '<none>' ? tagDialogImage.repo : ''}
		onOpenChange={(open) => {
			if (!open) tagDialogImage = null;
		}}
		onTagged={invalidateImages}
	/>
{/if}

{#if pushDialogImage}
	<ImagePushDialog
		imageId={pushDialogImage.id}
		environmentId={pushDialogImage.environmentId}
		repoTags={pushDialogImage.repoTags}
		bind:open={
			() => pushDialogImage !== null,
			(open) => {
				if (!open) pushDialogImage = null;
			}
		}
	/>
{/if}
{#if releaseNotesImage}
	<ImageReleaseNotesDialog
		bind:open={
			() => releaseNotesImage !== null,
			(open) => {
				if (!open) releaseNotesImage = null;
			}
		}
		environmentId={releaseNotesImage.environmentId}
		imageRef={releaseNotesImage.imageRef}
	/>
{/if}
