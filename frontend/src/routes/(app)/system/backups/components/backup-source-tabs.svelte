<script lang="ts">
	import { resolve } from '$app/paths';

	import { m } from '#lib/paraglide/messages.js';

	let {
		source,
		showSystem,
		showVolumes,
		showResources
	}: {
		source: 'system' | 'volume' | 'resources';
		showSystem: boolean;
		showVolumes: boolean;
		showResources: boolean;
	} = $props();
	const choices = $derived([
		...(showSystem ? [{ id: 'system', label: m.system() }] : []),
		...(showVolumes ? [{ id: 'volume', label: m.resource_volumes_cap() }] : []),
		...(showResources ? [{ id: 'resources', label: m.resources() }] : [])
	]);
</script>

<nav aria-label={m.backup_source()} class="mb-4 flex flex-wrap gap-2 border-b">
	{#each choices as choice (choice.id)}
		<a
			href={`${resolve('/(app)/system/backups')}?source=${choice.id}`}
			aria-current={choice.id === source ? 'page' : undefined}
			class="border-b-2 border-transparent px-3 py-2 text-sm text-muted-foreground hover:text-foreground aria-[current=page]:border-primary aria-[current=page]:text-foreground"
			>{choice.label}</a
		>
	{/each}
</nav>
