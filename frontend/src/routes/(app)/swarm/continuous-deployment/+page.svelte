<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';

	import ArcaneTable from '#lib/components/arcane-table/arcane-table.svelte';
	import { UniversalMobileCard, type ColumnSpec } from '#lib/components/arcane-table/index.js';
	import ResourceNameLink from '#lib/components/arcane-table/resource-name-link.svelte';
	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { EditIcon, RefreshIcon, StacksIcon, TrashIcon } from '#lib/icons/index.js';
	import { ResourcePageLayout, type ActionButton, type StatCardConfig } from '#lib/layouts/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import type { SwarmStackDeploymentRule } from '#lib/types/swarm.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { deploymentInterval, deploymentRulesHref, resolveImageLabel } from '#lib/utils/deployment-rules.js';
	import { formatOptionalDateTime } from '#lib/utils/formatting.js';

	import RuleEditor from './rule-editor.svelte';

	type RuleRow = SwarmStackDeploymentRule & { id: string };

	const queryClient = useQueryClient();
	const swarm = createQuery(() => swarmEnvironmentsQueryOptions('swarm-stacks:read'));
	const requested = $derived(page.url.searchParams.get('env'));
	const managers = $derived(swarm.data?.managers ?? []);
	const manager = $derived(requested ? managers.find(({ id }) => id === requested) : swarm.data?.environments[0]);
	const environmentId = $derived(manager?.id ?? '');
	const canEdit = $derived(!!environmentId && hasPermission('swarm-stacks:update', environmentId));
	const manualRelease = $derived(!!settingsStore.current?.manualStackRelease);
	const action = $derived(page.url.searchParams.get('action'));
	const name = $derived(page.url.searchParams.get('stack') ?? '');
	const returnTo = $derived.by(() => {
		const back = page.url.searchParams.get('back');
		if (back?.startsWith('/swarm/stacks/') && !back.includes('\\') && new URL(back, page.url.href).origin === page.url.origin)
			return back;
		return deploymentRulesHref(environmentId);
	});

	const rules = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'continuous-deployments'],
		queryFn: () => swarmService.listContinuousDeployments(environmentId),
		enabled: !!environmentId
	}));

	let requestOptions = $state<SearchPaginationSortRequest>({});
	let busy = $state(false);
	let error = $state('');
	const actionButtons = $derived<ActionButton[]>(
		canEdit && !manualRelease
			? [
					{
						id: 'add-deployment-rule',
						action: 'create',
						label: m.deployment_rule_add(),
						placement: 'primary',
						href: deploymentRulesHref(environmentId, { action: 'add' })
					}
				]
			: []
	);
	const statCards = $derived<StatCardConfig[]>([
		{ title: m.deployment_rules_configured(), value: rules.data?.length ?? 0, icon: StacksIcon },
		{ title: m.common_enabled(), value: rules.data?.filter((rule) => rule.enabled).length ?? 0, icon: RefreshIcon }
	]);

	const matches = $derived(
		(rules.data ?? []).filter((rule) => rule.stackName.toLowerCase().includes(requestOptions?.search?.toLowerCase() ?? ''))
	);
	const items = $derived({
		data: matches.map((rule) => ({ ...rule, id: rule.stackName })),
		pagination: { totalPages: 1, totalItems: matches.length, currentPage: 1, itemsPerPage: matches.length }
	});
	const columns: ColumnSpec<RuleRow>[] = [
		{ id: 'stackName', title: m.swarm_stack(), cell: Stack },
		{ id: 'enabled', title: m.common_status(), cell: Status },
		{ id: 'intervalMinutes', title: m.deployment_rule_interval(), cell: Interval },
		{ id: 'resolveImage', title: m.deployment_rule_resolve_image(), cell: Image },
		{ id: 'lastRun', title: m.backup_last_run(), cell: LastRun }
	];

	function detailHref(stackName: string) {
		const path = resolve('/(app)/swarm/stacks/[name]', { name: stackName });
		return `${path}?${new URLSearchParams({ env: environmentId, tab: 'deploy' })}` as typeof path;
	}

	async function toggle(rule: SwarmStackDeploymentRule) {
		busy = true;
		error = '';
		try {
			await swarmService.setContinuousDeployment(rule.stackName, environmentId, {
				intervalMinutes: rule.intervalMinutes,
				resolveImage: rule.resolveImage,
				enabled: !rule.enabled
			});
			await Promise.all([
				rules.refetch({ throwOnError: true }),
				queryClient.invalidateQueries({ queryKey: ['swarm', environmentId, 'deployment-rule', rule.stackName] })
			]);
		} catch (reason) {
			error = reason instanceof Error ? reason.message : m.common_unknown();
		} finally {
			busy = false;
		}
	}

	async function finish() {
		await Promise.all([
			rules.refetch(),
			queryClient.invalidateQueries({ queryKey: ['swarm', environmentId, 'deployment-rule'] })
		]);
		await goto(returnTo);
	}
</script>

{#snippet Stack({ item }: { item: RuleRow })}
	<ResourceNameLink href={detailHref(item.stackName)} hitArea="cell">
		<TableIdentityCell icon={StacksIcon} kind="stack">{item.stackName}</TableIdentityCell>
	</ResourceNameLink>
{/snippet}
{#snippet Status({ item }: { item: RuleRow })}
	<span class={item.enabled ? 'text-success' : 'text-muted-foreground'}>
		{item.enabled ? m.common_enabled() : m.deployment_rule_paused()}
	</span>
{/snippet}
{#snippet Interval({ item }: { item: RuleRow })}{deploymentInterval(item.intervalMinutes)}{/snippet}
{#snippet Image({ item }: { item: RuleRow })}{resolveImageLabel(item.resolveImage)}{/snippet}
{#snippet LastRun({ item }: { item: RuleRow })}
	{#if item.lastRun}<time datetime={item.lastRun.completedAt}>{formatOptionalDateTime(item.lastRun.completedAt)}</time>
		<span class="capitalize"> · {item.lastRun.status}</span>
	{:else}—{/if}
{/snippet}
{#snippet RowActions({ item }: { item: RuleRow })}
	<RowActionsMenu name={item.stackName}>
		<DropdownMenu.Item onclick={() => goto(detailHref(item.stackName))}>{m.common_view_details()}</DropdownMenu.Item>
		{#if canEdit}
			<DropdownMenu.Separator />
			<DropdownMenu.Item onclick={() => goto(deploymentRulesHref(environmentId, { action: 'edit', stack: item.stackName }))}>
				<EditIcon class="size-4" />{m.deployment_rule_edit()}
			</DropdownMenu.Item>
			<DropdownMenu.Item disabled={busy || (manualRelease && !item.enabled)} onclick={() => toggle(item)}>
				<RefreshIcon class="size-4" />{item.enabled ? m.deployment_rule_pause() : m.deployment_rule_resume()}
			</DropdownMenu.Item>
			<DropdownMenu.Separator />
			<DropdownMenu.Item
				variant="destructive"
				onclick={() => goto(deploymentRulesHref(environmentId, { action: 'remove', stack: item.stackName }))}
			>
				<TrashIcon class="size-4" />{m.deployment_rule_remove()}
			</DropdownMenu.Item>
		{/if}
	</RowActionsMenu>
{/snippet}

{#snippet mobileCard({ item }: { item: RuleRow })}
	<UniversalMobileCard
		{item}
		icon={() => ({ component: StacksIcon })}
		title={(rule) => rule.stackName}
		href={(rule) => detailHref(rule.stackName)}
		rowActions={RowActions}
		fields={[
			{ label: m.common_status(), getValue: (rule) => (rule.enabled ? m.common_enabled() : m.deployment_rule_paused()) },
			{ label: m.deployment_rule_interval(), getValue: (rule) => deploymentInterval(rule.intervalMinutes) },
			{ label: m.deployment_rule_resolve_image(), getValue: (rule) => resolveImageLabel(rule.resolveImage) },
			{ label: m.backup_last_run(), getValue: (rule) => formatOptionalDateTime(rule.lastRun?.completedAt) }
		]}
	/>
{/snippet}

{#if environmentId && canEdit && (action === 'add' || (name && (action === 'edit' || action === 'remove')))}
	{#key `${environmentId}:${action}:${name}`}
		<RuleEditor
			{environmentId}
			{action}
			{name}
			{returnTo}
			{manualRelease}
			existingRules={rules.data}
			rulesError={rules.error?.message}
			onComplete={finish}
		/>
	{/key}
{:else}
	<ResourcePageLayout title={m.swarm_continuous_deployment()} subtitle={m.deployment_rules_summary()} {actionButtons} {statCards}>
		{#snippet mainContent()}
			<div class="flex flex-wrap items-center justify-between gap-3">
				{#if managers.length > 1}
					<label class="flex items-center gap-2 text-sm">
						{m.cluster()}
						<select
							class="rounded-md border bg-background p-2"
							value={environmentId}
							onchange={(event) => goto(deploymentRulesHref(event.currentTarget.value))}
						>
							{#each managers as candidate (candidate.id)}<option value={candidate.id}>{candidate.name}</option>{/each}
						</select>
					</label>
				{/if}
			</div>
			{#if manualRelease}<p role="status">{m.deployment_rule_unavailable()}</p>{/if}
			{#if error}<p role="alert">{error}</p>{/if}
			{#if swarm.isError}<p role="alert">{swarm.error.message}</p>
			{:else if swarm.isPending}<p role="status">{m.common_loading()}</p>
			{:else if !manager}<p role="status">{m.deployment_rule_manager_required()}</p>
			{:else}
				<ArcaneTable
					contract="stack-deployment-rules"
					{items}
					{columns}
					bind:requestOptions
					rowActions={RowActions}
					{mobileCard}
					selectionDisabled
					withoutPagination
					withoutFilters
					loading={rules.isPending}
					refreshError={rules.error?.message}
					onRetry={() => rules.refetch()}
					persistKey="stack-deployment-rules"
				/>
			{/if}
		{/snippet}
	</ResourcePageLayout>
{/if}
