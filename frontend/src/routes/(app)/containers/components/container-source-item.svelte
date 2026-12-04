<script lang="ts">
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { useContainerSource } from '#lib/hooks/use-container-source.svelte.js';
	import { EditIcon } from '#lib/icons/index.js';
	import type { ContainerSummary } from '#lib/types/container.js';

	let {
		item,
		environmentId,
		disabled
	}: {
		item: ContainerSummary;
		environmentId: string;
		disabled: boolean;
	} = $props();
	const source = useContainerSource(
		() => item,
		() => environmentId
	);
</script>

{#if source.action}
	<DropdownMenu.Item onclick={source.open} disabled={disabled || source.saving}>
		<EditIcon class="size-4" />{source.action.label}
	</DropdownMenu.Item>
{/if}
