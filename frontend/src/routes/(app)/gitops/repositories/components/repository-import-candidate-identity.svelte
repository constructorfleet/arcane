<script lang="ts">
	import TableIdentityCell from '#lib/components/arcane-table/table-identity-cell.svelte';
	import type { IconType } from '#lib/icons/index.js';

	let { icon, name, path }: { icon: IconType; name: string; path: string } = $props();
</script>

<TableIdentityCell {icon}>
	<span class="break-all">{name}</span>
	{#snippet secondary()}<span class="text-sm break-all text-muted-foreground" title={path}>{path}</span>{/snippet}
</TableIdentityCell>
