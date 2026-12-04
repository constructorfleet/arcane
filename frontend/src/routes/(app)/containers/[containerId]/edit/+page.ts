import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import { containerDetailQuery, containerOwnershipQuery } from '#lib/query/containers.js';
import { hasPermission, isGlobalAdmin } from '#lib/utils/auth.js';
import { environmentHref, resolveDetailEnvironmentId } from '#lib/utils/environments.js';
import { contextualResourceHref, previousResourcePath } from '#lib/utils/resource-parent.js';
import { tryCatch } from '#lib/utils/try-catch.js';
import { composeWorkloadQuery, swarmSourceAction, swarmSourceQuery } from '#lib/utils/workload-source.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, parent, url }) => {
	const { queryClient } = await parent();
	const envId = await resolveDetailEnvironmentId(url);
	const { containerId } = params;
	const container = await queryClient.fetchQuery(containerDetailQuery(envId, containerId));
	const detail = environmentHref(resolve('/(app)/containers/[containerId]', { containerId }), envId);
	const origin = new URL(previousResourcePath(url.href, detail), url).href;
	const editorHref = (href: string) => contextualResourceHref(href, origin);
	if (container.labels?.['com.docker.swarm.service.id']) {
		const { data: verified } = await tryCatch(
			queryClient.fetchQuery(containerOwnershipQuery({ environmentId: envId, containerId }))
		);
		if (verified && hasPermission('swarm-stacks:read', verified.manager.id)) {
			const owner = {
				id: verified.serviceId,
				name: verified.serviceName,
				stackName: verified.stackName,
				independent: verified.independent
			};
			const result = await tryCatch(queryClient.fetchQuery(swarmSourceQuery(owner, verified.manager.id)));
			const action = swarmSourceAction({
				owner,
				environmentId: verified.manager.id,
				source: result.data ?? undefined,
				error: result.error,
				fromTask: true
			});
			if (action) redirect(302, editorHref(action.href));
		}
		redirect(302, detail);
	}
	if (container.adoptedSource) {
		if (!hasPermission('projects:read', envId) || !hasPermission('projects:update', envId)) redirect(302, detail);
		redirect(
			302,
			editorHref(
				environmentHref(
					resolve('/(app)/projects/[projectId]?tab=compose', {
						projectId: container.adoptedSource.projectId
					}),
					envId
				)
			)
		);
	}
	const name = container.composeInfo?.projectName ?? container.labels?.['com.docker.compose.project'];
	if (name) {
		const lookup = composeWorkloadQuery(name, envId);
		if (!lookup.enabled) redirect(302, detail);
		const { data: projects } = await tryCatch(queryClient.fetchQuery(lookup));
		if (!projects) redirect(302, detail);
		const project = projects.data.find((item) => item.name === name && !item.isDiscovered);
		if (project) {
			if (!hasPermission('projects:update', envId)) redirect(302, detail);
			redirect(
				302,
				editorHref(environmentHref(resolve('/(app)/projects/[projectId]?tab=compose', { projectId: project.id }), envId))
			);
		}
		if (
			envId === '0' &&
			isGlobalAdmin() &&
			container.labels?.['com.docker.compose.project.working_dir'] &&
			container.labels?.['com.docker.compose.project.config_files']
		)
			redirect(302, detail);
	}
	if (container.redeployDisabled || !hasPermission('projects:create', envId)) redirect(302, detail);
	redirect(
		302,
		editorHref(
			resolve(`/(app)/projects/new?fromContainers=${encodeURIComponent(containerId)}&fromEnv=${encodeURIComponent(envId)}`)
		)
	);
};
