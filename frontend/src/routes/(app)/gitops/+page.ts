import { redirect } from '@sveltejs/kit';

import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => {
	const params = new URLSearchParams(url.searchParams);
	const mode = params.get('mode');
	if ((mode && mode !== 'backup') || (params.get('action') === 'create' && mode !== 'backup')) {
		for (const key of ['action', 'mode', 'syncId', 'projectId', 'targetType']) params.delete(key);
	}
	params.set('source', 'resources');
	redirect(307, `/system/backups?${params}`);
};
