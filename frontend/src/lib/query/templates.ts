import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { templateService } from '#lib/services/template-service.js';
import type { TemplateKind } from '#lib/types/template.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';

export function templateListQuery(requestOptions: SearchPaginationSortRequest) {
	return queryOptions({
		queryKey: queryKeys.templates.list(requestOptions),
		queryFn: () => templateService.getTemplates(requestOptions)
	});
}

export function templateRequestForKind(options: SearchPaginationSortRequest, kind: TemplateKind): SearchPaginationSortRequest {
	return { ...options, filters: { ...options.filters, kind } };
}
