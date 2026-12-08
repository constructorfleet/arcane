import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import { gitRepositoryBranchesQuery } from '#lib/query/git-repositories.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { environmentHref } from '#lib/utils/environments.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, parent }) => {
	if (url.searchParams.get('kind') === 'service') {
		const services = resolve('/(app)/swarm/services');
		const environment = url.searchParams.get('env');
		redirect(307, environment ? environmentHref(services, environment) : services);
	}
	const id = url.searchParams.get('repository') ?? '';
	if (!id) return { id, branches: [], loadError: '' };

	const { queryClient } = await parent();
	const result = await tryCatch(queryClient.query(gitRepositoryBranchesQuery(id)));
	return {
		id,
		branches: result.data?.branches ?? [],
		loadError: result.error ? extractApiErrorMessage(result.error) : ''
	};
};
