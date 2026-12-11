import 'unplugin-icons/types/svelte';
import 'temporal-polyfill/types/global';
import type { SwarmStackPruneReport } from '#lib/types/swarm.js';

declare global {
	namespace App {
		interface PageState {
			stackPruneReport?: SwarmStackPruneReport;
		}
		interface Error {
			message: string;
			title?: string;
			status?: number;
			moduleLoadFailed?: boolean;
		}
	}
}

export {};
