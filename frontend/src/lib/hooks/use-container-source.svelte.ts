import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { createQuery } from '@tanstack/svelte-query';
import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import { containerOwnershipQuery } from '#lib/query/containers.js';
import { projectService } from '#lib/services/project-service.js';
import type { ContainerAdoptedSource } from '#lib/types/container.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { hasPermission, isGlobalAdmin } from '#lib/utils/auth.js';
import { environmentHref } from '#lib/utils/environments.js';
import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
import { tryCatch } from '#lib/utils/try-catch.js';
import { composeWorkloadQuery, swarmSourceAction, swarmSourceQuery } from '#lib/utils/workload-source.js';

export function useContainerSource(
	getContainer: () =>
		| {
				id: string;
				labels?: Record<string, string>;
				adoptedSource?: ContainerAdoptedSource;
				redeployDisabled?: boolean;
		  }
		| undefined,
	getEnvironmentId: () => string
) {
	const container = $derived(getContainer());
	const env = $derived(getEnvironmentId());
	const canRead = $derived(hasPermission('containers:read', env));
	const swarmTask = $derived(!!container?.labels?.['com.docker.swarm.service.id']);
	const projectName = $derived(container?.labels?.['com.docker.compose.project'] ?? '');
	const ownership = createQuery(() => ({
		...containerOwnershipQuery({ environmentId: env, containerId: container?.id ?? '' }),
		enabled: canRead && swarmTask
	}));
	const owner = $derived({
		id: ownership.data?.serviceId ?? '',
		name: ownership.data?.serviceName ?? '',
		stackName: ownership.data?.stackName,
		independent: ownership.data?.independent
	});
	const manager = $derived(ownership.data?.manager.id ?? '');
	const swarm = createQuery(() => swarmSourceQuery(owner, manager));
	const project = createQuery(() => {
		const options = composeWorkloadQuery(projectName, env);
		return { ...options, enabled: options.enabled && !swarmTask && !container?.adoptedSource };
	});
	const projectId = $derived(
		container?.adoptedSource?.projectId ?? project.data?.data.find((item) => item.name === projectName && !item.isDiscovered)?.id
	);
	let saving = $state(false);

	const action = $derived.by(() => {
		if (!container || !canRead) return;
		if (swarmTask)
			return swarmSourceAction({ owner, environmentId: manager, source: swarm.data, error: swarm.error, fromTask: true });
		if (projectId) {
			if (!hasPermission('projects:read', env) || !hasPermission('projects:update', env)) return;
			const href = resolve('/(app)/projects/[projectId]?tab=compose', { projectId });
			return { label: m.edit_compose_workload(), href: environmentHref(href, env) };
		}
		if (
			container.redeployDisabled ||
			!hasPermission('projects:create', env) ||
			(projectName && (!project.isEnabled || !project.isSuccess))
		)
			return;
		if (
			projectName &&
			env === '0' &&
			isGlobalAdmin() &&
			container.labels?.['com.docker.compose.project.working_dir'] &&
			container.labels?.['com.docker.compose.project.config_files']
		)
			return { label: m.onboard_compose_workload(), href: undefined };
		const query = new URLSearchParams({ fromContainers: container.id, fromEnv: env });
		return { label: m.onboard_compose_workload(), href: `${resolve('/(app)/projects/new')}?${query}` };
	});

	async function open() {
		if (!action || !container || saving) return;
		if (action.href) {
			await goto(resourceDetailHref(action.href));
			return;
		}
		const origin = location.href;
		const environmentId = env;
		saving = true;
		try {
			const result = await tryCatch(projectService.adoptComposeContainer(environmentId, container.id));
			if (result.error !== null) {
				toast.error(extractApiErrorMessage(result.error));
				return;
			}
			await Promise.all([project.refetch(), goto(origin, { refreshAll: true, replace: true })]);
		} finally {
			saving = false;
		}
	}

	return {
		get action() {
			return action;
		},
		get saving() {
			return saving;
		},
		ownership,
		open
	};
}
