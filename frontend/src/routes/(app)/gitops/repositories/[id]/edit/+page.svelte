<script lang="ts">
	import RepositoryConfiguration from '../../components/repository-configuration.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

{#key data.repository.id}
	<RepositoryConfiguration repositoryToEdit={data.repository} />
{/key}
