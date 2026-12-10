import { m } from '#lib/paraglide/messages.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { templateService } from '#lib/services/template-service.js';
import { throwPageLoadError } from '#lib/utils/api.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, parent }) => {
	const { queryClient } = await parent();
	const loaded = await tryCatch(
		queryClient.query({
			queryKey: queryKeys.templates.content(params.id),
			queryFn: () => templateService.getTemplateContent(params.id)
		})
	);
	if (loaded.error !== null) throwPageLoadError(loaded.error, m.common_load_failed({ resource: m.resource_template() }));
	const templateData = loaded.data;
	const allTemplates = templateData.template.isRemote
		? await queryClient.query({ queryKey: queryKeys.templates.allTemplates(), queryFn: () => templateService.getAllTemplates() })
		: [];
	return { templateData, allTemplates };
};
