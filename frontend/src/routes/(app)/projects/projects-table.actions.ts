import { toast } from 'svelte-sonner';

import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
import { m } from '#lib/paraglide/messages.js';
import { projectService } from '#lib/services/project-service.js';
import { deployOptionsStore } from '#lib/stores/deploy-options.store.svelte.js';
import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
import { rowKey } from '#lib/utils/environments.js';
import type { TableActionConfig } from '#lib/utils/table-action-types.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { ActionStatus } from './projects-table.helpers';

type ActionDeps = {
	refreshProjects: () => Promise<void>;
	actionStatus: Record<string, ActionStatus>;
};

type ProjectActionKind = 'start' | 'stop' | 'restart' | 'redeploy' | 'archive' | 'unarchive';

type ProjectActionConfig = TableActionConfig<ActionStatus>;

type DestroyConfirmResult = {
	checkboxes?: {
		volumes?: boolean;
		files?: boolean;
	};
	volumes?: boolean;
	files?: boolean;
};

type ProjectActions = {
	performProjectAction: (action: ProjectActionKind, id: string, environmentId: string) => Promise<void>;
	handleDestroyProject: (id: string, environmentId: string) => Promise<void>;
};

const projectActionConfigs: Record<ProjectActionKind, ProjectActionConfig> = {
	start: {
		status: 'starting',
		run: (id, environmentId) => projectService.deployProject(id, 'up', deployOptionsStore.takeRequestOptions(), environmentId),
		success: () => m.compose_start_success(),
		failure: () => m.compose_start_failed()
	},
	stop: {
		status: 'stopping',
		run: (id, environmentId) => projectService.downProject(id, environmentId),
		success: () => m.compose_down_success(),
		failure: () => m.compose_stop_failed()
	},
	restart: {
		status: 'restarting',
		run: (id, environmentId) => projectService.restartProject(id, undefined, environmentId),
		success: () => m.compose_restart_success(),
		failure: () => m.compose_restart_failed()
	},
	redeploy: {
		status: 'redeploying',
		run: (id, environmentId) =>
			projectService.deployProject(id, 'redeploy', deployOptionsStore.takeRequestOptions(), environmentId),
		success: () => m.compose_pull_success(),
		failure: () => m.compose_pull_failed()
	},
	archive: {
		status: 'archiving',
		run: (id, environmentId) => projectService.archiveProject(id, environmentId),
		success: () => m.compose_archive_success(),
		failure: () => m.compose_archive_failed()
	},
	unarchive: {
		status: 'unarchiving',
		run: (id, environmentId) => projectService.unarchiveProject(id, environmentId),
		success: () => m.compose_unarchive_success(),
		failure: () => m.compose_unarchive_failed()
	}
};

type RunProjectActionOptions = {
	action: ProjectActionKind;
	projectId: string;
	environmentId: string;
	setStatus: (status: ActionStatus) => void;
	onRefresh: () => Promise<unknown>;
};

export async function runProjectAction({
	action,
	projectId,
	environmentId,
	setStatus,
	onRefresh
}: RunProjectActionOptions): Promise<void> {
	const config = projectActionConfigs[action];
	setStatus(config.status);

	const operationResult = await tryCatch(
		(async () => {
			await handleApiResultWithCallbacks({
				result: await tryCatch(config.run(projectId, environmentId)),
				message: config.failure(),
				setLoadingState: (value) => {
					setStatus(value ? config.status : '');
				},
				onSuccess: async (data) => {
					toast.success(config.success(), activityToastOptions(extractActivityId(data)));
					await onRefresh();
				}
			});
		})()
	);
	if (operationResult.error !== null) {
		toast.error(m.common_action_failed());
		setStatus('');
	}
}

export function createProjectActions({ refreshProjects, actionStatus }: ActionDeps): ProjectActions {
	async function performProjectAction(action: ProjectActionKind, id: string, environmentId: string): Promise<void> {
		const key = rowKey({ id, environmentId, environmentTagged: true });
		await runProjectAction({
			action,
			projectId: id,
			environmentId,
			setStatus: (status) => {
				actionStatus[key] = status;
			},
			onRefresh: () => refreshProjects()
		});
	}

	async function handleDestroyProject(id: string, environmentId: string): Promise<void> {
		const key = rowKey({ id, environmentId, environmentTagged: true });
		openConfirmDialog({
			title: m.common_confirm_removal_title(),
			message: m.compose_confirm_removal_message(),
			checkboxes: [
				{
					id: 'volumes',
					label: m.confirm_remove_volumes_warning(),
					initialState: false
				}
			],
			confirm: {
				label: m.compose_destroy(),
				destructive: true,
				action: async (result: DestroyConfirmResult) => {
					const removeVolumes = !!(result?.checkboxes?.volumes ?? result?.volumes);
					actionStatus[key] = 'destroying';

					await handleApiResultWithCallbacks({
						result: await tryCatch(projectService.destroyProject(id, removeVolumes, environmentId)),
						message: m.compose_destroy_failed(),
						setLoadingState: (value) => {
							actionStatus[key] = value ? 'destroying' : '';
						},
						onSuccess: async (data) => {
							toast.success(m.compose_destroy_success(), activityToastOptions(extractActivityId(data)));
							await refreshProjects();
						}
					});
				}
			}
		});
	}

	return { performProjectAction, handleDestroyProject };
}
