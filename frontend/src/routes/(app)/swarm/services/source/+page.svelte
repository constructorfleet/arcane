<script lang="ts">
	import SourceEditor from '../../stacks/new/+page.svelte';

	let { data } = $props();
</script>

<SourceEditor {data} />
