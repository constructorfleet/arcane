import { error } from '@sveltejs/kit';

import { m } from '#lib/paraglide/messages.js';
import { environmentStore } from '#lib/stores/environment.store.svelte.js';
import { hasPermission } from '#lib/utils/auth.js';
import { resolveDetailEnvironmentId } from '#lib/utils/environments.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
	const environmentId = await resolveDetailEnvironmentId(url);
	if (!hasPermission('swarm:read', environmentId)) error(403, m.common_access_denied());
	return { environmentId, name: environmentStore.available.find(({ id }) => id === environmentId)?.name };
};
