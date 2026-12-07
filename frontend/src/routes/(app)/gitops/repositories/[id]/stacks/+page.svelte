<script lang="ts">
	import { page } from '$app/state';

	import RepositoryImportBrowser from '../../components/repository-import-browser.svelte';

	let { data }: import('./$types').PageProps = $props();
</script>

{#key page.params.id}
	<RepositoryImportBrowser
		id={page.params.id ?? ''}
		branchOptions={data.branches}
		initialRepository={data.repository}
		loadError={data.loadError}
	/>
{/key}
