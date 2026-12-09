import 'unplugin-icons/types/svelte';
import 'temporal-polyfill/types/global';

declare global {
	namespace App {
		interface Error {
			message: string;
			status?: number;
			moduleLoadFailed?: boolean;
		}
	}
}

export {};
