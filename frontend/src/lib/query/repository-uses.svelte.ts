import { createQueries, createQuery } from '@tanstack/svelte-query';

import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
import { gitOpsSyncListQuery } from '#lib/query/gitops.js';
import { swarmService } from '#lib/services/swarm-service.js';
import { readableEnvironments } from '#lib/utils/environments.js';

export function useRepositoryUses() {
	const swarm = createQuery(() => swarmEnvironmentsQueryOptions('swarm-stacks:read'));
	const storage = createQueries(() => ({
		queries: (swarm.data?.environments ?? []).map(({ id }) => ({
			queryKey: ['managed-storage', id],
			queryFn: () => swarmService.getManagedStorage(id)
		}))
	}));
	const storageRepositoryIds = $derived(new Set(storage.flatMap(({ data }) => (data?.repositoryId ? [data.repositoryId] : []))));
	const backupEnvironments = $derived(readableEnvironments('gitops:list'));
	const backupJobs = createQuery(() => ({
		...gitOpsSyncListQuery(backupEnvironments.map(({ id }) => id).join(','), backupEnvironments, {
			pagination: { page: 1, limit: -1 },
			filters: { mode: 'backup' }
		}),
		enabled: backupEnvironments.length > 0
	}));
	const backupRepositoryIds = $derived(
		new Set(backupJobs.data?.data.filter(({ mode }) => mode === 'backup').map(({ repositoryId }) => repositoryId))
	);

	return {
		get storageRepositoryIds() {
			return storageRepositoryIds;
		},
		get backupRepositoryIds() {
			return backupRepositoryIds;
		},
		get pending() {
			return swarm.isPending || storage.some((query) => query.isPending) || (backupJobs.isEnabled && backupJobs.isPending);
		}
	};
}
