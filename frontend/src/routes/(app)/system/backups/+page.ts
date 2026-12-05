import {
	s3DestinationAllQuery,
	systemBackupHistoryQuery,
	systemBackupPoliciesQuery,
	systemVolumeBackupConfigQuery
} from '#lib/query/backups.js';
import { environmentStore } from '#lib/stores/environment.store.svelte.js';
import { GLOBAL_SCOPE } from '#lib/types/role.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
import { userHasPermission } from '#lib/utils/auth.js';
import { readableEnvironments } from '#lib/utils/environments.js';
import { resolveInitialTableRequest } from '#lib/utils/tables.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, url }) => {
	const [{ queryClient, user }] = await Promise.all([parent(), environmentStore.ready]);
	const canReadBackups = userHasPermission(user, 'system-backups:read', GLOBAL_SCOPE);
	const canListSystemBackups = userHasPermission(user, 'system-backups:list', GLOBAL_SCOPE) || canReadBackups;
	const canListVolumes = readableEnvironments('volumes:read').length > 0 || canListSystemBackups;
	const canListResources = readableEnvironments('gitops:list').length > 0;
	const requested = url.searchParams.get('source');
	const available = [
		...(canListSystemBackups ? (['system'] as const) : []),
		...(canListVolumes ? (['volume'] as const) : []),
		...(canListResources ? (['resources'] as const) : [])
	];
	const source = available.find((value) => value === requested) ?? available[0] ?? 'system';
	const requestOptions = resolveInitialTableRequest('arcane-system-backups-table', {
		pagination: { page: 1, limit: 20 },
		sort: { column: 'createdAt', direction: 'desc' }
	} satisfies SearchPaginationSortRequest);
	const [backups, policyCollection, destinations, systemVolumePolicyCollection] = await Promise.all([
		source === 'resources'
			? undefined
			: queryClient.query(
					systemBackupHistoryQuery(environmentStore.shownKey, readableEnvironments('volumes:read'), requestOptions, source)
				),
		canReadBackups && source !== 'resources'
			? queryClient.query(systemBackupPoliciesQuery())
			: { policies: [], recoveryKeyStored: false, executionSupported: undefined },
		source !== 'resources' && userHasPermission(user, 's3-destinations:list', GLOBAL_SCOPE)
			? queryClient.query(s3DestinationAllQuery())
			: [],
		canReadBackups && source === 'volume' ? queryClient.query(systemVolumeBackupConfigQuery()) : { policies: [] }
	]);
	return {
		source,
		canListSystemBackups,
		canListVolumes,
		canListResources,
		backups,
		policyCollection,
		destinations,
		systemVolumePolicyCollection,
		requestOptions
	};
};
