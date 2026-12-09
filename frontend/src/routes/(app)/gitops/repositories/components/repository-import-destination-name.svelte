<script lang="ts">
	import { Input } from '#lib/components/ui/input/index.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		value = $bindable(),
		label,
		disabled = false,
		invalid = false
	}: {
		value: string;
		label: string;
		disabled?: boolean;
		invalid?: boolean;
	} = $props();
</script>

<Input aria-label={label} bind:value {disabled} />
{#if invalid}<p class="text-sm text-destructive">{m.stack_name_conflict()}</p>{/if}
