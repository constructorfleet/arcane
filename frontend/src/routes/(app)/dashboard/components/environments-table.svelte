<script lang="ts" module>
	import type { ActionButton } from '#lib/components/action-button-group/index.js';
	import type { Environment } from '#lib/types/environment.js';
	import type { SystemStats } from '#lib/types/system.js';
	import type { DashboardLiveStatsStatus } from '#lib/types/ui/dashboard.js';
	import type { RiskBand, VulnerabilityScoreStatus } from '#lib/types/vulnerability.js';

	export interface EnvironmentTableRow {
		environment: Environment;
		online: boolean;
		loading: boolean;
		running: number;
		total: number;
		images: number;
		podCount: number | null;
		updates: number;
		reclaimable: number | null;
		risk: { score: number; band: RiskBand; status: VulnerabilityScoreStatus } | null;
		versionText: string | null;
		updateAvailable: boolean;
		menuButtons: ActionButton[];
	}
</script>

<script lang="ts">
	import { resolve } from '$app/paths';

	import { actionConfigs, type ActionConfig } from '#lib/components/arcane-button/index.js';
	import { ResourceNameLink } from '#lib/components/arcane-table/index.js';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import MemoryRing from '#lib/components/memory-ring.svelte';
	import MetricRing, { type MetricRingVariant } from '#lib/components/metric-ring.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { AgentIcon, UpdateIcon, VerifiedCheckIcon, type IconType } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { featureStore } from '#lib/stores/features.store.svelte.js';
	import { cn } from '#lib/utils.js';
	import { getEnvironmentStatusVariant, resolveEnvironmentStatus } from '#lib/utils/docker.js';
	import { bytes, formatRelativeTime } from '#lib/utils/formatting.js';
	import { getRiskBandDisplay } from '#lib/utils/vulnerability.js';

	import { getUsageTone } from '../../containers/container-table.helpers';
	import { getCpuMetric, getDiskMetric, getMemoryMetric } from '../overview.helpers';

	let {
		rows,
		getLiveStatsState,
		getLiveStatsStatus
	}: {
		rows: EnvironmentTableRow[];
		getLiveStatsState: (environmentId: string) => { stats: SystemStats | null } | null;
		getLiveStatsStatus: (environment: Environment) => DashboardLiveStatsStatus;
	} = $props();
	const showVulnerabilities = $derived(rows.some((row) => featureStore.isEnabled('vulnerabilityManagement', row.environment.id)));
	const showPods = $derived(rows.some((row) => row.podCount !== null));
</script>

{#snippet actionCount(count: number, icon: IconType)}
	{@const Icon = count > 0 ? icon : VerifiedCheckIcon}
	<ResourceNameLink
		hitArea="cell"
		href={resolve('/(app)/updates')}
		class={cn(
			'inline-flex items-center gap-1.5 text-sm tabular-nums transition-colors hover:underline',
			count === 0 ? 'text-muted-foreground' : 'text-update'
		)}
	>
		<Icon class={cn('size-3.5 shrink-0', count === 0 && 'text-success')} />
		{count}
	</ResourceNameLink>
{/snippet}

{#snippet riskScore(risk: EnvironmentTableRow['risk'])}
	{#if risk}
		{@const band = getRiskBandDisplay(risk.band, risk.status)}
		<ResourceNameLink
			hitArea="cell"
			href={resolve('/(app)/security')}
			class="inline-flex items-center gap-2 text-sm tabular-nums hover:underline"
			title={band.label}
		>
			<span class="size-2 shrink-0 rounded-full {band.barClass}"></span>
			{risk.status === 'unavailable' ? '–' : risk.score}
		</ResourceNameLink>
	{:else}
		<span class="text-xs text-muted-foreground">—</span>
	{/if}
{/snippet}

{#snippet metric(
	value: number | null,
	variant: MetricRingVariant,
	status: DashboardLiveStatsStatus,
	memoryUsed?: number,
	memoryTotal?: number
)}
	{#if status === 'loading'}
		<div class="ml-auto size-11 animate-pulse rounded-full bg-muted"></div>
	{:else if status === 'denied'}
		<span class="text-xs text-muted-foreground" title={m.common_access_denied()}>—</span>
	{:else if value === null || Number.isNaN(value)}
		<span class="text-xs text-muted-foreground" title={status === 'unavailable' ? m.stats_unavailable() : undefined}>—</span>
	{:else}
		<span
			class={cn('flex justify-end', status === 'stale' && 'opacity-60')}
			title={status === 'stale' ? m.stats_stale() : undefined}
		>
			{#if memoryUsed !== undefined}
				<MemoryRing used={memoryUsed} total={memoryTotal} tone={getUsageTone(value)} size={44} />
			{:else}
				<MetricRing percent={value} {variant} tone={getUsageTone(value)} size={44} stroke={3}>
					<span class="text-xs font-medium text-foreground tabular-nums">{Math.round(value)}%</span>
				</MetricRing>
			{/if}
		</span>
	{/if}
{/snippet}

<div class="overflow-x-auto">
	<Table.Root contract="dashboard-agents">
		<Table.Header>
			<Table.Row>
				<Table.Head pinned><span class="sr-only">{m.common_actions()}</span></Table.Head>
				<Table.Head>{m.common_name()}</Table.Head>
				<Table.Head>{m.common_version()}</Table.Head>
				<Table.Head>{m.common_status()}</Table.Head>
				<Table.Head class="text-right">{m.containers()}</Table.Head>
				<Table.Head class="text-right">{m.images()}</Table.Head>
				{#if showPods}<Table.Head class="text-right">{m.podman_pods_title()}</Table.Head>{/if}
				<Table.Head class="text-right">{m.updates()}</Table.Head>
				{#if showVulnerabilities}<Table.Head class="text-right">{m.risk()}</Table.Head>{/if}
				<Table.Head class="text-right">{m.reclaimable()}</Table.Head>
				<Table.Head class="text-right">{m.cpu_usage()}</Table.Head>
				<Table.Head class="text-right">{m.memory_usage()}</Table.Head>
				<Table.Head class="text-right">{m.disk()}</Table.Head>
			</Table.Row>
		</Table.Header>
		<Table.Body>
			{#each rows as row (row.environment.id)}
				{@const stats = getLiveStatsState(row.environment.id)?.stats ?? null}
				{@const statsStatus = getLiveStatsStatus(row.environment)}
				<Table.Row>
					<Table.Cell pinned>
						<RowActionsMenu name={row.environment.name}>
							{#each row.menuButtons as button (button.id)}
								{@const config = actionConfigs[button.action] as ActionConfig}
								{@const Icon = button.icon ?? config.IconComponent}
								{@const destructive = button.destructive || config.tone === 'outline-destructive'}
								{#if destructive}<DropdownMenu.Separator />{/if}
								<DropdownMenu.Item
									variant={destructive ? 'destructive' : 'default'}
									disabled={button.disabled || button.loading}
									title={button.disabledReason}
									onclick={() => button.onclick?.()}
								>
									{#if button.loading}<Spinner class="size-4" />{:else if Icon}<Icon class="size-4" />{/if}
									{button.label}
								</DropdownMenu.Item>
							{/each}
						</RowActionsMenu>
					</Table.Cell>
					<Table.Cell data-column-id="name">
						<div class="flex min-w-0 items-center gap-2">
							<ResourceNameLink hitArea="cell" href={resolve('/(app)/agents/[id]', { id: row.environment.id })}>
								<TableIdentityCell
									icon={AgentIcon}
									kind="agent"
									status={getEnvironmentStatusVariant(resolveEnvironmentStatus(row.environment))}
									>{row.environment.name}</TableIdentityCell
								>
							</ResourceNameLink>
							{#if row.podCount !== null}
								<Badge variant="purple" size="sm">{m.podman()}</Badge>
							{/if}
						</div>
						{#if statsStatus === 'unavailable'}
							<p class="text-xs text-muted-foreground">{m.stats_unavailable()}</p>
						{/if}
					</Table.Cell>
					<Table.Cell>
						{#if row.versionText}
							<Badge variant="gray" size="sm" mono>
								{row.versionText}
								{#if row.updateAvailable}
									<span class="ml-1.5 inline-flex h-2 w-2 rounded-full bg-warning"></span>
								{/if}
							</Badge>
						{:else if row.loading}
							<Skeleton class="h-4 w-20" />
						{:else}
							<span class="text-xs text-muted-foreground">—</span>
						{/if}
					</Table.Cell>
					<Table.Cell>
						<span class="flex items-center gap-2">
							<span class={cn('size-2 rounded-full', row.online ? 'bg-success' : 'bg-muted-foreground/40')}></span>
							<span class="text-sm text-muted-foreground">{row.online ? m.common_online() : m.common_offline()}</span>
						</span>
					</Table.Cell>
					{#if !row.online}
						<Table.Cell colspan={7 + Number(showVulnerabilities) + Number(showPods)}>
							<span class="text-sm text-muted-foreground">
								{row.environment.lastSeen
									? m.offline_last_seen({ time: formatRelativeTime(row.environment.lastSeen) })
									: m.common_offline()}
							</span>
						</Table.Cell>
					{:else if row.loading}
						<Table.Cell colspan={7 + Number(showVulnerabilities) + Number(showPods)}
							><Skeleton class="h-4 w-full max-w-md" /></Table.Cell
						>
					{:else}
						<Table.Cell class="text-right"><span class="tabular-nums">{row.running}/{row.total}</span></Table.Cell>
						<Table.Cell class="text-right"><span class="tabular-nums">{row.images}</span></Table.Cell>
						{#if showPods}
							<Table.Cell class="text-right">
								{#if row.podCount === null}
									<span class="text-xs text-muted-foreground">—</span>
								{:else}
									<span class="tabular-nums">{row.podCount}</span>
								{/if}
							</Table.Cell>
						{/if}
						<Table.Cell class="text-right">{@render actionCount(row.updates, UpdateIcon)}</Table.Cell>
						{#if showVulnerabilities}
							<Table.Cell class="text-right">
								{#if featureStore.isEnabled('vulnerabilityManagement', row.environment.id)}
									{@render riskScore(row.risk)}
								{/if}
							</Table.Cell>
						{/if}
						<Table.Cell class="text-right">
							{#if row.reclaimable === null}
								<span class="text-xs text-muted-foreground">—</span>
							{:else}
								<span class="text-sm whitespace-nowrap tabular-nums"
									>{bytes.format(row.reclaimable, { unitSeparator: ' ' }) ?? '-'}</span
								>
							{/if}
						</Table.Cell>
						<Table.Cell class="text-right">{@render metric(getCpuMetric(stats), 'cpu', statsStatus)}</Table.Cell>
						<Table.Cell class="text-right"
							>{@render metric(getMemoryMetric(stats), 'memory', statsStatus, stats?.memoryUsage, stats?.memoryTotal)}</Table.Cell
						>
						<Table.Cell class="text-right">{@render metric(getDiskMetric(stats), 'disk', statsStatus)}</Table.Cell>
					{/if}
				</Table.Row>
			{/each}
		</Table.Body>
	</Table.Root>
</div>
