import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import { containerDetailQuery, containerOwnershipQuery } from '#lib/query/containers.js';
import { projectService } from '#lib/services/project-service.js';
import { hasPermission } from '#lib/utils/auth.js';
import { environmentHref, resolveDetailEnvironmentId } from '#lib/utils/environments.js';
import { contextualResourceHref, previousResourcePath } from '#lib/utils/resource-parent.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, parent, url }) => {
	const { queryClient } = await parent();
	const envId = await resolveDetailEnvironmentId(url);
	const { containerId } = params;
	const container = await queryClient.fetchQuery(containerDetailQuery(envId, containerId));
	const detail = environmentHref(resolve('/(app)/containers/[containerId]', { containerId }), envId);
	const origin = new URL(previousResourcePath(url.href, detail), url).href;
	const editorHref = (href: string) => contextualResourceHref(href, origin);
	if (container.redeployDisabled) redirect(302, detail);
	if (container.labels?.['com.docker.swarm.service.id']) {
		const owner = await queryClient.fetchQuery(containerOwnershipQuery({ environmentId: envId, containerId }));
		if (owner)
			redirect(
				302,
				editorHref(
					environmentHref(
						resolve('/(app)/swarm/services/[serviceId]?edit=1', { serviceId: container.labels['com.docker.swarm.service.id'] }),
						owner.manager.id
					)
				)
			);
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
	if (container.composeInfo && hasPermission('projects:read', envId)) {
		const name = container.composeInfo.projectName;
		const projects = await projectService.getProjectsForEnvironment(envId, {
			filters: { name },
			pagination: { page: 1, limit: 20 }
		});
		const project = projects.data.find((item) => item.name === name && !item.isDiscovered);
		if (project)
			redirect(
				302,
				editorHref(environmentHref(resolve('/(app)/projects/[projectId]?tab=compose', { projectId: project.id }), envId))
			);
	}
	if (!hasPermission('projects:create', envId)) redirect(302, detail);
	redirect(
		302,
		editorHref(
			resolve(`/(app)/projects/new?fromContainers=${encodeURIComponent(containerId)}&fromEnv=${encodeURIComponent(envId)}`)
		)
	);
};
