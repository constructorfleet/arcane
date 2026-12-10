<script lang="ts">
	import { resolve } from '$app/paths';

	import ErrorView from '#lib/components/error.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<ErrorView
	embedded
	actionLabel={m.common_back_to({ resource: m.resource_networks_cap() })}
	actionHref={resolve('/(app)/networks')}
/>
