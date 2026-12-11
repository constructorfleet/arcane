import { toast } from 'svelte-sonner';

import type { ActionButton } from '#lib/components/action-button-group/types.js';
import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
import { ContainersIcon, PlayIcon, RedeployIcon, StopIcon, TrashIcon, type IconType } from '#lib/icons/index.js';
import { m } from '#lib/paraglide/messages.js';
import { projectService } from '#lib/services/project-service.js';
import { deployOptionsStore } from '#lib/stores/deploy-options.store.svelte.js';
import type { Project } from '#lib/types/project.js';
import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import { rowKey } from '#lib/utils/environments.js';
import type { TableActionConfig } from '#lib/utils/table-action-types.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { ActionStatus } from './projects-table.helpers';

type ActionDeps = {
	refreshProjects: () => Promise<void>;
	actionStatus: Record<string, ActionStatus>;
	onDeleted?: () => Promise<unknown>;
};

type ProjectActionKind = 'start' | 'stop' | 'restart' | 'redeploy' | 'unarchive';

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

export function createProjectActions({ refreshProjects, actionStatus, onDeleted }: ActionDeps): ProjectActions {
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
				label: m.common_delete(),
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
							if (onDeleted) await onDeleted();
							else await refreshProjects();
						}
					});
				}
			}
		});
	}

	return { performProjectAction, handleDestroyProject };
}

type ProjectMenuAction = ActionButton & { icon: IconType; onclick: () => void };

export function projectLifecycleActions(
	project: Project,
	environmentId: string,
	status: ActionStatus,
	execute: ProjectActions,
	disabledReason?: string
): ProjectMenuAction[] {
	if (project.isDiscovered) return [];
	const active = project.status === 'running' || project.status === 'partially running';
	const blocked = !!status || !!disabledReason;
	const redeployReason = project.redeployDisabled ? m.common_redeploy_disabled_arcane_self() : disabledReason;
	const run = (action: ProjectActionKind) => () => void execute.performProjectAction(action, project.id, environmentId);
	const actions: ProjectMenuAction[] = [];
	if (project.isArchived) {
		if (hasPermission('projects:archive', environmentId)) {
			actions.push({
				id: 'unarchive',
				action: 'archive',
				placement: 'overflow',
				label: m.projects_unarchive(),
				icon: ContainersIcon,
				onclick: run('unarchive'),
				disabled: !!status,
				loading: status === 'unarchiving'
			});
		}
	} else {
		if (active && hasPermission('projects:down', environmentId)) {
			actions.push({
				id: 'down',
				action: 'stop',
				placement: 'overflow',
				group: 'lifecycle',
				label: m.common_down(),
				icon: StopIcon,
				onclick: run('stop'),
				disabled: blocked,
				disabledReason,
				loading: status === 'stopping'
			});
		}
		if (hasPermission('projects:deploy', environmentId)) {
			actions.push({
				id: 'deploy',
				action: 'deploy',
				placement: 'overflow',
				group: 'deploy',
				label: m.deploy_saved_source(),
				icon: PlayIcon,
				onclick: run('start'),
				disabled: blocked || (active && !!redeployReason),
				disabledReason: active ? redeployReason : disabledReason,
				loading: status === 'starting'
			});
			if (active) {
				actions.push({
					id: 'redeploy',
					action: 'redeploy',
					placement: 'overflow',
					group: 'deploy',
					label: m.compose_pull_redeploy(),
					icon: RedeployIcon,
					onclick: run('redeploy'),
					disabled: blocked || !!redeployReason,
					disabledReason: redeployReason,
					loading: status === 'redeploying'
				});
			}
		}
	}
	if (hasPermission('projects:delete', environmentId)) {
		actions.push({
			id: 'delete',
			action: 'remove',
			placement: 'overflow',
			group: 'danger',
			label: m.common_delete(),
			icon: TrashIcon,
			disabled: !!status,
			loading: status === 'destroying',
			destructive: true,
			onclick: () => void execute.handleDestroyProject(project.id, environmentId)
		});
	}
	return actions;
}
