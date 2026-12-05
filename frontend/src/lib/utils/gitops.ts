import type { GitOpsSync } from '#lib/types/gitops.js';
// Mirrors the backend's workspace lock, which deliberately omits the project-root .env.
export function syncedPaths(sync: GitOpsSync): string[] {
	try {
		const parsed: unknown = JSON.parse(sync.syncedFiles ?? '[]');
		return Array.isArray(parsed) ? parsed.filter((entry) => typeof entry === 'string' && entry) : [];
	} catch {
		return [];
	}
}
