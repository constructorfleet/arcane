<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQuery, keepPreviousData, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { AlertIcon, CheckIcon, CloseIcon, EventsIcon, InfoIcon, PauseIcon, PlayIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { eventListQuery, eventStatsQuery } from '#lib/query/events.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { eventService } from '#lib/services/event-service.js';
	import { GLOBAL_SCOPE } from '#lib/types/role.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { bulkConfirmAndRun } from '#lib/utils/bulk-actions.js';

	import EventTable from './components/event-table.svelte';

	let { data } = $props();

	let selectedIds = $state<string[]>([]);
	let requestOptions = $state(untrack(() => data.eventRequestOptions));
	let isDeleting = $state(false);
	const queryClient = useQueryClient();
	const refreshIntervals = [5000, 15_000, 30_000, 60_000];
	let refreshInterval = $state(15_000);
	let refreshPaused = $state(false);
	const refreshOptions = $derived({
		refetchInterval: refreshPaused ? (false as const) : refreshInterval,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false
	});

	let requestScope = untrack(() => data.imageUpdateRef);
	$effect.pre(() => {
		if (data.imageUpdateRef === requestScope) return;
		requestScope = data.imageUpdateRef;
		untrack(() => {
			requestOptions = data.eventRequestOptions;
			selectedIds = [];
		});
	});

	// The load already cached the first page under its key; seeding every key with it would hide other pages and filters.
	const eventsQuery = createQuery(() => ({
		...eventListQuery(
			data.imageUpdateRef
				? { ...requestOptions, filters: { ...requestOptions.filters, imageUpdateRef: data.imageUpdateRef, severity: 'error' } }
				: requestOptions
		),
		placeholderData: data.imageUpdateRef ? undefined : keepPreviousData,
		...refreshOptions
	}));

	const statsQuery = createQuery(() => ({
		...eventStatsQuery(),
		initialData: data.eventStats,
		...refreshOptions
	}));

	const events = $derived(eventsQuery.data ?? data.events);
	const counts = $derived(statsQuery.data);
	const isRefreshing = $derived(eventsQuery.isFetching && !eventsQuery.isPending);

	async function refresh() {
		await Promise.all([eventsQuery.refetch(), statsQuery.refetch()]);
	}

	function pauseRefresh() {
		refreshPaused = true;
		void queryClient.cancelQueries({ queryKey: queryKeys.events.global });
	}

	function toggleRefresh() {
		if (refreshPaused) {
			refreshPaused = false;
			void refresh();
		} else {
			pauseRefresh();
		}
	}

	const activeSeverities = $derived.by(() => {
		const value = requestOptions.filters?.['severity'];
		if (Array.isArray(value)) {
			return value.map(String);
		}
		return value ? [String(value)] : [];
	});

	function toggleSeverityFilter(severity: string) {
		const next = activeSeverities.includes(severity)
			? activeSeverities.filter((s) => s !== severity)
			: [...activeSeverities, severity];
		const filters = { ...requestOptions.filters };
		if (next.length) {
			filters['severity'] = next;
		} else {
			delete filters['severity'];
		}
		requestOptions = {
			...requestOptions,
			filters: Object.keys(filters).length ? filters : undefined,
			pagination: { page: 1, limit: requestOptions.pagination?.limit ?? 20 }
		};
	}

	function handleDeleteSelected() {
		if (selectedIds.length === 0) return;
		const ids = [...selectedIds];

		bulkConfirmAndRun({
			ids,
			title: m.events_delete_selected_title({ count: ids.length }),
			message: m.events_delete_selected_message({ count: ids.length }),
			confirmLabel: m.common_delete(),
			destructive: true,
			run: (eventId) => eventService.delete(eventId),
			messages: {
				success: (count) => m.common_bulk_delete_success({ count, resource: m.events_title() }),
				partial: (success, total, failed) => m.common_bulk_delete_partial({ success, total, failed, resource: m.events_title() }),
				failure: () => m.common_bulk_delete_failed({ count: ids.length, resource: m.events_title() })
			},
			setLoading: (loading) => (isDeleting = loading),
			onComplete: async ({ success }) => {
				if (success > 0) await refresh();
			},
			clearSelection: () => (selectedIds = []),
			sequential: true
		});
	}

	const canManageEvents = $derived(hasPermission('events:delete', GLOBAL_SCOPE));

	const actionButtons: ActionButton[] = $derived([
		...(selectedIds.length > 0 && canManageEvents
			? [
					{
						id: 'remove-selected',
						action: 'remove' as const,
						group: 'danger' as const,
						destructive: true,
						label: m.common_remove_selected(),
						onclick: handleDeleteSelected,
						loading: isDeleting,
						disabled: isDeleting
					}
				]
			: []),
		{
			id: 'refresh',
			action: 'refresh' as const,
			placement: 'secondary',
			iconOnly: true,
			label: m.common_refresh(),
			onclick: refresh,
			loading: isRefreshing,
			disabled: isRefreshing
		}
	]);

	const statCards: StatCardConfig[] = $derived([
		{
			title: m.events_total(),
			value: counts?.total ?? 0,
			icon: EventsIcon
		},
		{
			title: m.info(),
			value: counts?.info ?? 0,
			icon: InfoIcon,
			iconColor: 'text-info',
			onclick: () => toggleSeverityFilter('info'),
			active: activeSeverities.includes('info')
		},
		{
			title: m.common_success(),
			value: counts?.success ?? 0,
			icon: CheckIcon,
			iconColor: 'text-success',
			onclick: () => toggleSeverityFilter('success'),
			active: activeSeverities.includes('success')
		},
		{
			title: m.warning(),
			value: counts?.warning ?? 0,
			icon: AlertIcon,
			iconColor: 'text-warning',
			onclick: () => toggleSeverityFilter('warning'),
			active: activeSeverities.includes('warning')
		},
		{
			title: m.common_error(),
			value: counts?.error ?? 0,
			icon: CloseIcon,
			iconColor: 'text-destructive',
			onclick: () => toggleSeverityFilter('error'),
			active: activeSeverities.includes('error')
		}
	]);
</script>

<ResourcePageLayout
	title={m.events_title()}
	subtitle={data.imageUpdateRef || m.events_subtitle()}
	{actionButtons}
	statCards={data.imageUpdateRef ? [] : statCards}
>
	{#snippet mainContent()}
		{#if data.imageUpdateRef}
			{#if data.source}
				<a href={data.source} class="mr-4 mb-3 inline-block text-sm text-primary-text hover:underline">{m.images()}</a>
			{/if}
			<a href={resolve('/(app)/events')} class="mb-3 inline-block text-sm text-primary-text hover:underline"
				>{m.common_view_all()}</a
			>
		{/if}
		<div class="mb-3 flex flex-wrap items-center gap-2">
			<label class="inline-flex flex-wrap items-center gap-2 text-sm font-medium">
				{m.events_refresh_frequency()}
				<select
					bind:value={refreshInterval}
					class="h-9 rounded-md border border-input bg-background px-3 text-sm focus-visible:ring-2 focus-visible:ring-ring"
				>
					{#each refreshIntervals as interval (interval)}
						<option value={interval}>{m.events_refresh_seconds({ count: interval / 1000 })}</option>
					{/each}
				</select>
			</label>
			<ArcaneButton
				action="pause"
				tone="outline"
				icon={refreshPaused ? PlayIcon : PauseIcon}
				customLabel={refreshPaused ? m.events_resume_refresh() : m.events_pause_refresh()}
				onclick={toggleRefresh}
			/>
		</div>
		{#key data.imageUpdateRef}
			<EventTable {events} bind:selectedIds bind:requestOptions scoped={!!data.imageUpdateRef} onRowExpanded={pauseRefresh} />
		{/key}
	{/snippet}
</ResourcePageLayout>
