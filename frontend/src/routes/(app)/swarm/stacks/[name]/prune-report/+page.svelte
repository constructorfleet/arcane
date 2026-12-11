<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';

	import * as Table from '#lib/components/ui/table/index.js';
	import { StacksIcon } from '#lib/icons/index.js';
	import ResourceDetailLayout from '#lib/layouts/resource-detail-layout.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { SwarmStackFileVersion } from '#lib/types/swarm.js';

	const report = $derived(page.state.stackPruneReport);
	const rows = $derived([
		...(report?.removed ?? []).map((version) => ({ ...version, status: 'removed' as const })),
		...(report?.retained ?? []).map((version) => ({ ...version, status: 'retained' as const }))
	]);
	const reasons: Record<NonNullable<SwarmStackFileVersion['reasons']>[number], () => string> = {
		service: m.swarm_stack_prune_reason_service,
		rollback: m.swarm_stack_prune_reason_rollback,
		task: m.swarm_stack_prune_reason_task,
		in_use: m.swarm_stack_prune_reason_in_use
	};
	const backUrl = $derived(
		resolve('/(app)/swarm/stacks/[name]', { name: page.params.name ?? '' }) +
			'?' +
			new URLSearchParams({ env: page.url.searchParams.get('env') ?? '' })
	);
</script>

<ResourceDetailLayout title={m.swarm_stack_prune_report()} subtitle={page.params.name} icon={StacksIcon} {backUrl}>
	{#if !report}
		<p role="status">{m.swarm_stack_prune_report_expired()}</p>
	{:else if rows.length === 0}
		<p role="status">{m.swarm_stack_prune_report_empty()}</p>
	{:else}
		<Table.Root contract="stack-prune-report">
			<Table.Header>
				<Table.Row>
					<Table.Head>{m.common_name()}</Table.Head>
					<Table.Head>{m.common_type()}</Table.Head>
					<Table.Head>{m.common_status()}</Table.Head>
					<Table.Head>{m.swarm_stack_prune_report_reason()}</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each rows as row (`${row.kind}:${row.name}`)}
					<Table.Row>
						<Table.Cell class="max-w-80 break-all whitespace-normal">{row.name}</Table.Cell>
						<Table.Cell>{row.kind === 'config' ? m.swarm_configs_title() : m.swarm_secrets_title()}</Table.Cell>
						<Table.Cell
							>{row.status === 'removed'
								? m.swarm_stack_prune_report_removed()
								: m.swarm_stack_prune_report_retained()}</Table.Cell
						>
						<Table.Cell class="whitespace-normal">
							{row.reasons?.map((reason) => reasons[reason]()).join(', ') || '—'}
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{/if}
</ResourceDetailLayout>
