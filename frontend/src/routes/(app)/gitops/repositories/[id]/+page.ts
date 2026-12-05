import { m } from '#lib/paraglide/messages.js';
import { gitRepositoryService } from '#lib/services/git-repository-service.js';
import { throwPageLoadError } from '#lib/utils/api.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params }) => {
	const result = await tryCatch(gitRepositoryService.getRepository(params.id));
	if (result.error !== null) throwPageLoadError(result.error, m.common_load_failed({ resource: m.resource_repository() }));
	return { repository: result.data };
};
