import { error } from '@sveltejs/kit';

import { m } from '#lib/paraglide/messages.js';
import { hasShownPermission } from '#lib/utils/environments.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	await parent();
	if (!hasShownPermission('git-repositories:create')) error(403, m.common_access_denied());
};
