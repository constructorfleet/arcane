import { load as loadSource } from '../../stacks/new/+page.js';
import type { PageLoad } from './$types';

export const load = ((event) =>
	loadSource({
		...event,
		route: { id: '/(app)/swarm/stacks/new' }
	})) satisfies PageLoad;
