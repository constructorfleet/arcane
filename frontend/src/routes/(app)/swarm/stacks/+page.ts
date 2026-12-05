import { swarmEnvironmentsQueryOptions } from '#lib/components/swarm/swarm-environments.js';
import { m } from '#lib/paraglide/messages.js';
import { swarmStackListQuery } from '#lib/query/swarm.js';
import { environmentStore } from '#lib/stores/environment.store.svelte.js';
import { throwPageLoadError } from '#lib/utils/api.js';
import { resolveLinkedListAgent } from '#lib/utils/environments.js';
import { resourceTablePage } from '#lib/utils/resource-navigation.js';
import { resolveInitialListPageRequest } from '#lib/utils/tables.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, url }) => {
	const [{ queryClient }] = await Promise.all([parent(), environmentStore.ready]);
	const environmentId = resolveLinkedListAgent(url, 'swarm-stacks:list');
	const requestOptions = resolveInitialListPageRequest('arcane-swarm-stacks-table', {
		column: 'name',
		direction: 'asc'
	});

	if (requestOptions.pagination) requestOptions.pagination.page = resourceTablePage(url.searchParams.get('tablePage'));

	const result = await tryCatch(
		(async () => {
			const swarm = await queryClient.query(swarmEnvironmentsQueryOptions('swarm-stacks:list', { environmentId }));
			const stacks = await queryClient.query(swarmStackListQuery(swarm, requestOptions));
			return { swarm, stacks };
		})()
	);
	if (result.error !== null) {
		throwPageLoadError(result.error, m.common_load_failed({ resource: m.swarm_stacks_title() }));
	}

	return {
		swarm: result.data.swarm,
		environmentId,
		stacks: result.data.stacks,
		requestOptions
	};
};
