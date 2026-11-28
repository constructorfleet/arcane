<script lang="ts">
	import type { HTMLTableAttributes } from 'svelte/elements';

	import { tableContracts, type TableContractId } from '#lib/components/arcane-table/table-contracts.js';
	import { cn, type WithElementRef } from '#lib/utils.js';

	let {
		contract,
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLTableAttributes> & { contract: TableContractId } = $props();
</script>

<div data-slot="table-container" class="relative w-full">
	<table
		bind:this={ref}
		data-slot="table"
		class={cn('w-full caption-bottom text-sm', className)}
		{...restProps}
		data-table-contract={contract}
		data-table-kind={tableContracts[contract].kind}
	>
		{@render children?.()}
	</table>
</div>
