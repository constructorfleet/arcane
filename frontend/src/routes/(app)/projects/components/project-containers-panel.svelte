<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import { m } from '#lib/paraglide/messages.js';
	import { containerListQuery } from '#lib/query/containers.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { environmentName } from '#lib/utils/environments.js';

	import ContainerTable from '../../containers/components/container-table.svelte';

	let { projectId, environmentId }: { projectId: string; environmentId: string } = $props();
	let selectedIds = $state<string[]>([]);
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });

	const containers = createQuery(() =>
		containerListQuery(environmentId, [{ id: environmentId, name: environmentName(environmentId) }], {
			...requestOptions,
			filters: { ...requestOptions.filters, projectId }
		})
	);
</script>

{#if containers.data}
	<ContainerTable
		projectScoped
		showEnvironment={false}
		scope={environmentId}
		containers={containers.data}
		bind:selectedIds
		bind:requestOptions
		onRetry={() => containers.refetch()}
		refreshError={containers.error}
	/>
{:else if containers.isError}
	<p role="alert" class="p-4 text-sm text-destructive">{extractApiErrorMessage(containers.error)}</p>
{:else}
	<p role="status" class="p-4 text-sm text-muted-foreground">{m.common_loading()}</p>
{/if}
