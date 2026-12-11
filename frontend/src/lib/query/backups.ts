import { queryOptions } from '@tanstack/svelte-query';

import { m } from '#lib/paraglide/messages.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { s3DestinationService } from '#lib/services/s3-destination-service.js';
import { systemBackupService } from '#lib/services/system-backup-service.js';
import { environmentStore, LOCAL_DOCKER_ENVIRONMENT_ID, type EnvironmentRef } from '#lib/stores/environment.store.svelte.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
import { fetchAcrossEnvironments } from '#lib/utils/environments.js';

export function systemBackupHistoryQuery(
	scope: string,
	environments: EnvironmentRef[],
	requestOptions: SearchPaginationSortRequest,
	resourceType?: 'system' | 'volume',
	managerOnly = false
) {
	const request = resourceType ? { ...requestOptions, filters: { ...requestOptions.filters, resourceType } } : requestOptions;
	return queryOptions({
		queryKey: queryKeys.systemBackups.history(managerOnly ? LOCAL_DOCKER_ENVIRONMENT_ID : scope, request),
		queryFn: () => {
			if (managerOnly || (resourceType === 'system' && environments.length === 0)) {
				const manager = environmentStore.getLocalEnvironment() ?? { id: LOCAL_DOCKER_ENVIRONMENT_ID, name: m.manager() };
				return fetchAcrossEnvironments([manager], request, (_id, options, config) =>
					systemBackupService.listManagerHistory(options, config)
				);
			}
			if (environments.length > 0) {
				return fetchAcrossEnvironments(environments, request, (id, options, config) =>
					systemBackupService.listHistory(id, options, config)
				);
			}
			return fetchAcrossEnvironments(
				environmentStore.available.filter((env) => env.id === LOCAL_DOCKER_ENVIRONMENT_ID),
				request,
				(_id, options, config) => systemBackupService.listManagerHistory(options, config)
			);
		}
	});
}

export function systemBackupPoliciesQuery() {
	return queryOptions({
		queryKey: queryKeys.systemBackups.policies(),
		queryFn: () => systemBackupService.getPolicies()
	});
}

export function systemVolumeBackupConfigQuery() {
	return queryOptions({
		queryKey: queryKeys.systemBackups.systemVolumeConfig(),
		queryFn: () => systemBackupService.getSystemVolumeConfig()
	});
}

export function s3DestinationListQuery(requestOptions: SearchPaginationSortRequest) {
	return queryOptions({
		queryKey: queryKeys.s3Destinations.list(requestOptions),
		queryFn: () => s3DestinationService.list(requestOptions)
	});
}

export function s3DestinationAllQuery() {
	return queryOptions({
		queryKey: queryKeys.s3Destinations.listAll(),
		queryFn: () => s3DestinationService.listAll()
	});
}
