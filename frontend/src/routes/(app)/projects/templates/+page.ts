import { templateListQuery, templateRequestForKind } from '#lib/query/templates.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
import { resolveInitialTableRequest } from '#lib/utils/tables.js';
import { tryCatch } from '#lib/utils/try-catch.js';
import { templateKindFromQuery } from '#lib/utils/typed-template.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, url }) => {
	const { queryClient } = await parent();
	const kind = templateKindFromQuery(url.searchParams.get('tab'), 'stack');
	const templateRequestOptions = resolveInitialTableRequest('arcane-template-gallery', {
		pagination: { page: 1, limit: 20 },
		sort: { column: 'name', direction: 'asc' }
	} satisfies SearchPaginationSortRequest);
	const result = await tryCatch(queryClient.query(templateListQuery(templateRequestForKind(templateRequestOptions, kind))));

	return {
		kind,
		templates: result.data ?? {
			data: [],
			pagination: { currentPage: 1, totalPages: 0, totalItems: 0, itemsPerPage: 20 }
		},
		templateRequestOptions
	};
};
