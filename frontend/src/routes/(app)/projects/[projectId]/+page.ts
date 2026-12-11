import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import type { PageLoad } from './$types';
import { loadProjectPage } from './project-page-load.js';

export const load: PageLoad = (event) => {
	const { params, url } = event;
	if (url.searchParams.get('from') === 'gitops') redirect(307, '/system/backups?source=resources');
	if (url.searchParams.get('tab') === 'compose' || url.searchParams.get('viewOnly') === '1') {
		const search = new URLSearchParams(url.search);
		search.delete('tab');
		redirect(307, resolve(`/(app)/projects/[projectId]/edit?${search}`, { projectId: params.projectId }));
	}
	return loadProjectPage(event);
};
