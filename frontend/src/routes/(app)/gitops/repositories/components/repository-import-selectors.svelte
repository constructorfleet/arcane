<script lang="ts">
	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Selector = {
		items: { value: string; label: string }[];
		value: string;
		onSelect: (value: string) => void;
	};

	let {
		repository,
		branch,
		host,
		loadingRepositories = false,
		disabled = false
	}: {
		repository?: Selector;
		branch?: Selector;
		host?: Selector;
		loadingRepositories?: boolean;
		disabled?: boolean;
	} = $props();
</script>

<div class="flex flex-col gap-2 sm:flex-row">
	{#if repository || branch}
		<div class="grid w-full max-w-lg auto-cols-fr grid-flow-col gap-2">
			{#if repository}
				<SearchableSelect
					{...repository}
					aria-label={m.git_sync_repository()}
					selectText={loadingRepositories ? m.common_loading() : m.git_sync_repository()}
					{disabled}
					class="w-full min-w-0"
					menuWidth="wide"
				/>
			{/if}
			{#if branch}
				<SearchableSelect {...branch} aria-label={m.git_sync_branch()} {disabled} class="w-full min-w-0" menuWidth="wide" />
			{/if}
		</div>
	{/if}
	{#if host}
		<div class="w-full max-w-xs">
			<SearchableSelect
				{...host}
				aria-label={m.deploy_host()}
				selectText={m.deploy_host()}
				{disabled}
				class="w-full min-w-0"
				menuWidth="wide"
			/>
		</div>
	{/if}
</div>
