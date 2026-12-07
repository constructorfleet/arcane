import { gitRepositoryBranchesQuery } from '#lib/query/git-repositories.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, parent }) => {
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
