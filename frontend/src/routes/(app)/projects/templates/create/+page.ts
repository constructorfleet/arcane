import { loadGlobalVariablesOrEmpty } from '#lib/utils/template-load.js';
import { templateKindFromQuery } from '#lib/utils/typed-template.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, url }) => {
	const { queryClient } = await parent();

	const globalVariables = await loadGlobalVariablesOrEmpty(queryClient);

	return { globalVariables, kind: templateKindFromQuery(url.searchParams.get('kind'), 'compose') };
};
