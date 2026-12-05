import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import { gitRepositoryListQuery } from '#lib/query/git-repositories.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
import { resolveInitialTableRequest } from '#lib/utils/tables.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, url }) => {
	const repositoryId = url.searchParams.get('repository');
	if (repositoryId) redirect(307, resolve('/(app)/gitops/repositories/[id]', { id: repositoryId }));
	const { queryClient } = await parent();

	const repositoryRequestOptions = resolveInitialTableRequest('arcane-git-repositories-table', {
		pagination: {
			page: 1,
			limit: 20
		},
		sort: {
			column: 'name',
			direction: 'asc'
		}
	} satisfies SearchPaginationSortRequest);

	const repositories = await queryClient.query(gitRepositoryListQuery(repositoryRequestOptions));

	return { repositories, repositoryRequestOptions };
};
