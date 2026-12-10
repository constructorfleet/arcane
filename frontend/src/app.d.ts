import 'unplugin-icons/types/svelte';
import 'temporal-polyfill/types/global';

declare global {
	namespace App {
		interface Error {
			message: string;
			title?: string;
			status?: number;
			moduleLoadFailed?: boolean;
		}
	}
}

export {};
