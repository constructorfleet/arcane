import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import { loadProjectPage } from '../project-page-load.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async (event) => {
	const data = await loadProjectPage(event, true);
	if (data.project.isDiscovered) {
		redirect(307, resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(data.envId)}`, { projectId: data.projectId }));
	}
	return data;
};
