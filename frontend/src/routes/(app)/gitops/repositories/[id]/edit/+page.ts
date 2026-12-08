import { error } from '@sveltejs/kit';

import { m } from '#lib/paraglide/messages.js';
import { gitRepositoryService } from '#lib/services/git-repository-service.js';
import { throwPageLoadError } from '#lib/utils/api.js';
import { hasShownPermission } from '#lib/utils/environments.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, params }) => {
	await parent();
	if (!hasShownPermission('git-repositories:update')) error(403, m.common_access_denied());
	const result = await tryCatch(gitRepositoryService.getRepository(params.id));
	if (result.error !== null) throwPageLoadError(result.error, m.common_load_failed({ resource: m.resource_repository() }));
	return { repository: result.data };
};
