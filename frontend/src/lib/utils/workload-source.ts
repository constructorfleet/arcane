import { resolve } from '$app/paths';
import { queryOptions } from '@tanstack/svelte-query';

import { m } from '#lib/paraglide/messages.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { projectService } from '#lib/services/project-service.js';
import { swarmService } from '#lib/services/swarm-service.js';
import type { Project } from '#lib/types/project.js';
import type { SwarmStackSource } from '#lib/types/swarm.js';

import { extractApiErrorStatus } from './api.js';
import { hasPermission } from './auth.js';
import { hasStackSourceService, stackSourceOwnsService } from './stack-resource-source.js';

export interface SwarmSourceOwner {
	id: string;
	name: string;
	stackName?: string | null;
	independent?: boolean;
}

export function swarmSourceQuery(owner: SwarmSourceOwner, environmentId: string) {
	const name = owner.stackName || owner.name;
	return queryOptions({
		queryKey: [...queryKeys.swarm.stackSource(environmentId, name), owner.stackName ? 'stack' : 'service'],
		queryFn: () =>
			owner.stackName
				? swarmService.getStackSource(name, environmentId)
				: swarmService.getIndependentServiceSource(name, environmentId),
		enabled: !!name && hasPermission('swarm-stacks:read', environmentId),
		retry: false
	});
}

export function swarmSourceAction(options: {
	owner: SwarmSourceOwner;
	environmentId: string;
	source?: SwarmStackSource;
	error?: unknown;
	fromTask?: boolean;
}) {
	const { owner, environmentId, source, error, fromTask } = options;
	if (!hasPermission('swarm-stacks:read', environmentId) || !hasPermission('swarm-services:read', environmentId)) return;
	const { stackName, name } = owner;
	const key = stackName && name.startsWith(stackName + '_') ? name.slice(stackName.length + 1) : name;
	const ownerName = stackName || name;
	const query = new URLSearchParams({ env: environmentId });
	if (!source) {
		if (
			extractApiErrorStatus(error) !== 404 ||
			!hasPermission('swarm-stacks:create', environmentId) ||
			(!stackName &&
				(!hasPermission('swarm-services:update', environmentId) || !hasPermission('swarm-services:create', environmentId)))
		)
			return;
		query.set('adoptStack', ownerName);
		if (!stackName) query.set('fromService', owner.id);
		const path = resolve(stackName ? '/(app)/swarm/stacks/new' : '/(app)/swarm/services/source');
		return { label: stackName ? m.onboard_stack() : m.onboard_service(), href: `${path}?${query}` };
	}

	if (
		!hasPermission('swarm-stacks:update', environmentId) ||
		!stackSourceOwnsService(source, { id: owner.id, key, standalone: !stackName, independent: owner.independent })
	)
		return;
	query.set('fromStack', ownerName);
	if (source.serviceSource) {
		query.set('serviceSource', '1');
	} else {
		query.set('service', key);
		query.set('title', name);
		if (!hasStackSourceService(source.composeContent, key)) query.set('file', 'override');
	}
	const path = resolve(source.serviceSource ? '/(app)/swarm/services/source' : '/(app)/swarm/stacks/new');
	return { label: fromTask ? m.edit_owning_service() : m.swarm_edit_service(), href: `${path}?${query}` };
}

export function composeWorkloadQuery(name: string, environmentId: string) {
	const request = { filters: { name }, pagination: { page: 1, limit: 20 } };
	return queryOptions({
		queryKey: queryKeys.projects.list(environmentId, request),
		queryFn: () => projectService.getProjectsForEnvironment(environmentId, request),
		enabled: !!name && hasPermission('projects:read', environmentId)
	});
}

export function composeOnboardHref(containerId: string, environmentId: string) {
	const query = new URLSearchParams({ fromContainers: containerId, fromEnv: environmentId });
	return `${resolve('/(app)/projects/new')}?${query}`;
}

export function projectOnboardHref(project: Project | undefined, environmentId: string) {
	if (
		!project?.isDiscovered ||
		project.redeployDisabled ||
		!hasPermission('projects:create', environmentId) ||
		!hasPermission('containers:read', environmentId)
	)
		return;
	const runtime = project.runtimeServices?.find((service) => service.containerId);
	if (runtime?.containerId) return composeOnboardHref(runtime.containerId, environmentId);
}
