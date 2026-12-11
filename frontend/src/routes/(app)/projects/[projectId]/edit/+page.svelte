<script lang="ts">
	import ProjectPage from '../project-page.svelte';

	let { data } = $props();
</script>

<ProjectPage {data} editor />
