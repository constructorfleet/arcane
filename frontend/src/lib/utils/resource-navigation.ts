import { resolve } from '$app/paths';
import { page } from '$app/state';
import type { ResolvedPathname } from '$app/types';

import { isInAppPath } from '#lib/utils/auth.js';
import { environmentHref } from '#lib/utils/environments.js';
import { contextualResourceHref } from '#lib/utils/resource-parent.js';

export { previousResourcePath, resourceTablePage } from '#lib/utils/resource-parent.js';

export function resourceDetailHref(href: string): string {
	return contextualResourceHref(href, (page.shallow?.url ?? page.url).href);
}

export function resourceTableHref(href: string, tablePage: number | undefined): string {
	const source = new URL((page.shallow?.url ?? page.url).href);
	if (tablePage && tablePage > 1) source.searchParams.set('tablePage', String(tablePage));
	else source.searchParams.delete('tablePage');
	return contextualResourceHref(href, source.href);
}

export function repositoryImportHref(kind: 'stack' | 'service' | 'compose', environmentId?: string): string {
	const query = new URLSearchParams({ kind });
	if (environmentId) query.set('env', environmentId);
	return resourceDetailHref(`${resolve('/(app)/gitops/repositories/import')}?${query}`);
}

export function clusterJoinHref(managerEnvironmentId: string, targetEnvironmentId?: string): ResolvedPathname {
	const path = resolve('/(app)/swarm/cluster/join');
	const target = targetEnvironmentId ? path + '?target=' + encodeURIComponent(targetEnvironmentId) : path;
	const href = resourceDetailHref(environmentHref(target, managerEnvironmentId));
	return isInAppPath(href) ? href : path;
}
