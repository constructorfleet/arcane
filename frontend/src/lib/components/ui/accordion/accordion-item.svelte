<script lang="ts">
	import { Accordion as AccordionPrimitive } from 'bits-ui';

	import { cn } from '#lib/utils.js';

	let {
		ref = $bindable(null),
		class: className,
		variant = 'default',
		...restProps
	}: AccordionPrimitive.ItemProps & {
		variant?: 'default' | 'plain';
	} = $props();
</script>

<AccordionPrimitive.Item bind:ref class={cn(variant === 'default' && 'border-b', className)} {...restProps} />
