<script lang="ts">
	import { page } from '$app/state';

	import RepositoryImportBrowser from '../components/repository-import-browser.svelte';

	let { data }: import('./$types').PageProps = $props();
	const requestedKind = $derived(page.url.searchParams.get('kind'));
	const kind = $derived(requestedKind === 'compose' || requestedKind === 'service' ? requestedKind : 'stack');
</script>

{#key `${data.id}:${kind}`}
	<RepositoryImportBrowser id={data.id} {kind} branchOptions={data.branches} loadError={data.loadError} chooseRepository />
{/key}
