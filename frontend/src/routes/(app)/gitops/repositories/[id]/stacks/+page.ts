import { gitRepositoryBranchesQuery } from '#lib/query/git-repositories.js';
import { gitRepositoryService } from '#lib/services/git-repository-service.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, parent }) => {
	const { queryClient } = await parent();
	const repository = await tryCatch(gitRepositoryService.getRepository(params.id));
	if (repository.error) return { repository: undefined, branches: [], loadError: extractApiErrorMessage(repository.error) };
	if (!repository.data.enabled) return { repository: repository.data, branches: [], loadError: '' };

	const result = await tryCatch(queryClient.query(gitRepositoryBranchesQuery(params.id)));
	return {
		repository: repository.data,
		branches: result.data?.branches ?? [],
		loadError: result.error ? extractApiErrorMessage(result.error) : ''
	};
};
