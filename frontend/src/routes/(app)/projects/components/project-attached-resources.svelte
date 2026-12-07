<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import { m } from '#lib/paraglide/messages.js';
	import { containerListQuery } from '#lib/query/containers.js';
	import { networkListQuery } from '#lib/query/networks.js';
	import { volumeListQuery } from '#lib/query/volumes.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { environmentName } from '#lib/utils/environments.js';

	import NetworkTable from '../../networks/components/network-table.svelte';
	import VolumeTable from '../../volumes/components/volume-table.svelte';

	let { kind, projectId, environmentId }: { kind: 'networks' | 'volumes'; projectId: string; environmentId: string } = $props();
	let selectedIds = $state<string[]>([]);
	let requestOptions = $state<SearchPaginationSortRequest>({ pagination: { page: 1, limit: 20 } });
	const environments = $derived([{ id: environmentId, name: environmentName(environmentId) }]);
	const containers = createQuery(() =>
		containerListQuery(environmentId, environments, {
			pagination: { page: 1, limit: -1 },
			filters: { projectId },
			includeHidden: true
		})
	);
	const networkIds = $derived(
		[
			...new Set(
				(containers.data?.data ?? []).flatMap((container) =>
					Object.values(container.networkSettings?.networks ?? {}).flatMap(({ networkId }) => (networkId ? [networkId] : []))
				)
			)
		].sort()
	);
	const volumeNames = $derived(
		[
			...new Set(
				(containers.data?.data ?? []).flatMap((container) =>
					(container.mounts ?? []).flatMap((mount) => (mount.type === 'volume' && mount.name ? [mount.name] : []))
				)
			)
		].sort()
	);
	const networks = createQuery(() => ({
		...networkListQuery(environmentId, networkIds.length ? environments : [], {
			...requestOptions,
			filters: { ...requestOptions.filters, networkIds }
		}),
		enabled: kind === 'networks' && containers.isSuccess
	}));
	const volumes = createQuery(() => ({
		...volumeListQuery(environmentId, volumeNames.length ? environments : [], {
			...requestOptions,
			filters: { ...requestOptions.filters, volumeNames }
		}),
		enabled: kind === 'volumes' && containers.isSuccess
	}));
	const failure = $derived(containers.error ?? (kind === 'networks' ? networks.error : volumes.error));
</script>

{#if failure}
	<p class="p-4 text-sm text-destructive" role="alert">{extractApiErrorMessage(failure)}</p>
{:else if kind === 'networks' && networks.data}
	<NetworkTable
		showEnvironment={false}
		networks={networks.data}
		bind:selectedIds
		bind:requestOptions
		onRetry={async () => {
			await containers.refetch();
			await networks.refetch();
		}}
	/>
{:else if kind === 'volumes' && volumes.data}
	<VolumeTable
		showEnvironment={false}
		volumes={volumes.data}
		bind:selectedIds
		bind:requestOptions
		onRetry={async () => {
			await containers.refetch();
			await volumes.refetch();
		}}
	/>
{:else}
	<p class="p-4 text-sm text-muted-foreground" role="status">{m.common_loading()}</p>
{/if}
