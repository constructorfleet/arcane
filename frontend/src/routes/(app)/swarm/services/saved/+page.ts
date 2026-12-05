import { redirect } from '@sveltejs/kit';

import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => {
	const env = url.searchParams.get('env');
	redirect(307, '/swarm/services' + (env ? '?' + new URLSearchParams({ env }) : ''));
};
