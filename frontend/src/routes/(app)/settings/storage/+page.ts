import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import type { PageLoad } from './$types';

export const load: PageLoad = ({ url }) => {
	redirect(308, resolve('/(app)/system/managed-storage/settings') + url.search);
};
