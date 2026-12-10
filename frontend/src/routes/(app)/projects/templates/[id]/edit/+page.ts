import { error } from '@sveltejs/kit';

import { m } from '#lib/paraglide/messages.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { templateService } from '#lib/services/template-service.js';
import { throwPageLoadError } from '#lib/utils/api.js';
import { hasShownPermission } from '#lib/utils/environments.js';
import { loadGlobalVariablesOrEmpty } from '#lib/utils/template-load.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, parent }) => {
	const { queryClient } = await parent();
	if (!hasShownPermission('templates:update')) error(403, m.common_access_denied());
	const result = await tryCatch(
		queryClient.query({
			queryKey: queryKeys.templates.content(params.id),
			queryFn: () => templateService.getTemplateContent(params.id)
		})
	);
	if (result.error !== null) throwPageLoadError(result.error, m.common_load_failed({ resource: m.resource_template() }));
	if (result.data.template.isRemote) error(403, m.common_access_denied());
	return { templateData: result.data, globalVariables: await loadGlobalVariablesOrEmpty(queryClient) };
};
