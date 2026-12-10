<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import type { EnvironmentFailure } from '#lib/utils/environments.js';

	let { failures }: { failures: EnvironmentFailure[] } = $props();

	const groups = $derived.by(() => {
		const disconnected: EnvironmentFailure[] = [];
		const other: EnvironmentFailure[] = [];
		for (const failure of failures) {
			const group = /^agent is not connected[.!]?$/i.test(failure.message.trim()) ? disconnected : other;
			group.push(failure);
		}
		return { disconnected, other };
	});
</script>

{#if groups.disconnected.length}
	<p class="wrap-anywhere">
		{groups.disconnected.length === 1 ? m.node_load_agent_disconnected() : m.node_load_agents_disconnected()}
		{#each groups.disconnected as { environment }, index (environment.id)}
			{#if index > 0}{', '}{/if}<strong class="font-semibold text-foreground">{environment.name}</strong>
		{/each}
	</p>
{/if}
{#if groups.other.length}
	<p>
		{groups.other.length === 1 ? m.node_load_failed() : m.nodes_load_failed()}
	</p>
	<ul class="flex flex-wrap gap-x-4">
		{#each groups.other as { environment, message } (environment.id)}
			<li class="min-w-0 wrap-anywhere">
				<strong class="font-semibold text-foreground">{environment.name}</strong> — {message}
			</li>
		{/each}
	</ul>
{/if}
