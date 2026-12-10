<script lang="ts">
	import { resolve } from '$app/paths';

	import ErrorView from '#lib/components/error.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<ErrorView
	embedded
	title={m.common_load_failed({ resource: m.project() })}
	actionLabel={m.common_back_to({ resource: m.projects_title() })}
	actionHref={resolve('/(app)/projects')}
/>
