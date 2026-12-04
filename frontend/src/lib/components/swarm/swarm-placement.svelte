<script lang="ts">
	import { KeyValueCard, KeyValueGrid } from '#lib/components/resource-detail/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { SwarmPlacement } from '#lib/utils/swarm-placement.js';

	let { value }: { value: SwarmPlacement } = $props();
</script>

<KeyValueGrid>
	{#if value.constraints?.length}
		<KeyValueCard label={m.swarm_placement_constraints()} class="lg:col-span-2">
			<ul class="space-y-1">
				{#each value.constraints as constraint, index (`${index}:${constraint}`)}
					<li><code class="wrap-break-word">{constraint}</code></li>
				{/each}
			</ul>
		</KeyValueCard>
	{/if}
	{#if value.max_replicas_per_node !== undefined}
		<KeyValueCard label={m.swarm_max_replicas_per_node()}>{value.max_replicas_per_node}</KeyValueCard>
	{/if}
</KeyValueGrid>
