<script lang="ts">
	import { goto } from '$app/navigation';
	import { createQuery } from '@tanstack/svelte-query';

	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { EditIcon } from '#lib/icons/index.js';
	import type { SwarmKvKind, SwarmKvSummary } from '#lib/types/ui/swarm.js';
	import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
	import { swarmKvSourceActionQuery } from '#lib/utils/swarm-kv.js';

	let { kind, item, environmentId }: { kind: SwarmKvKind; item: SwarmKvSummary; environmentId: string } = $props();
	const sourceAction = createQuery(() => swarmKvSourceActionQuery(kind, item, environmentId));
</script>

{#if sourceAction.data}
	{@const action = sourceAction.data}
	<DropdownMenu.Item onclick={() => goto(resourceDetailHref(action.href))}>
		<EditIcon class="size-4" />{action.label}
	</DropdownMenu.Item>
{/if}
