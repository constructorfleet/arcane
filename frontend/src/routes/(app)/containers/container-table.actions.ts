import { toast } from 'svelte-sonner';

// fallow-ignore-file code-duplication -- project and global tables already delegate removal to confirmAndRemoveContainer; only state callbacks differ
import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
import { m } from '#lib/paraglide/messages.js';
import { containerService } from '#lib/services/container-service.js';
import type { Activity } from '#lib/types/activity.js';
import type { ContainerSummary } from '#lib/types/container.js';
import { activityToastOptions, extractActivityId } from '#lib/utils/activity-toast.js';
import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
import {
	confirmAndRemoveContainer,
	confirmAndUpdateContainer,
	runContainerLifecycleAction
} from '#lib/utils/container-actions.js';
import { rowKey, type EnvironmentRow } from '#lib/utils/environments.js';
import type { TableActionConfig } from '#lib/utils/table-action-types.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import { getContainerDisplayName, type ActionStatus } from './container-table.helpers';

type ActionDeps = {
	refreshContainers: () => Promise<unknown>;
	actionStatus: Record<string, ActionStatus>;
	onUpdateAccepted: (activity: Activity) => void;
	canRefreshUpdates: () => boolean;
};

type ContainerRow = EnvironmentRow<ContainerSummary>;

type ContainerActionKind = 'start' | 'stop' | 'restart' | 'pause' | 'unpause' | 'redeploy';

type ContainerActionConfig = TableActionConfig<ActionStatus>;

const containerActionConfigs: Record<
	Exclude<ContainerActionKind, 'start' | 'stop' | 'restart' | 'pause' | 'unpause'>,
	ContainerActionConfig
> = {
	redeploy: {
		status: 'redeploying',
		run: (id, environmentId) => containerService.redeployContainer(id, environmentId),
		success: () => m.container_redeploy_success(),
		failure: () => m.container_redeploy_failed()
	}
};

export function createContainerActions({ refreshContainers, actionStatus, onUpdateAccepted, canRefreshUpdates }: ActionDeps) {
	async function performContainerAction(action: ContainerActionKind, item: ContainerRow) {
		const { id, environmentId } = item;
		const key = rowKey({ id, environmentId, environmentTagged: true });
		if (action === 'start' || action === 'stop' || action === 'restart' || action === 'pause' || action === 'unpause') {
			await runContainerLifecycleAction({
				action,
				containerId: id,
				containerName: getContainerDisplayName(item),
				environmentId,
				setStatus: (status) => {
					actionStatus[key] = status;
				},
				onRefresh: refreshContainers
			});
			return;
		}

		const config = containerActionConfigs[action];
		actionStatus[key] = config.status;

		const operationResult = await tryCatch(
			(async () => {
				await handleApiResultWithCallbacks({
					result: await tryCatch(config.run(id, environmentId)),
					message: config.failure(),
					setLoadingState: (value) => {
						actionStatus[key] = value ? config.status : '';
					},
					async onSuccess(data) {
						toast.success(config.success(), activityToastOptions(extractActivityId(data)));
						await refreshContainers();
					}
				});
			})()
		);
		if (operationResult.error !== null) {
			const error = operationResult.error;

			console.error('Container action failed:', error);
			toast.error(m.containers_action_error());
			actionStatus[key] = '';
		}
	}

	async function handleRemoveContainer(id: string, name: string, environmentId: string) {
		const key = rowKey({ id, environmentId, environmentTagged: true });
		confirmAndRemoveContainer({
			containerId: id,
			containerName: name,
			environmentId,
			setStatus: (status) => {
				actionStatus[key] = status;
			},
			onRefresh: refreshContainers
		});
	}

	async function handleUpdateContainer(container: ContainerRow) {
		const key = rowKey(container);
		const containerName = getContainerDisplayName(container);

		confirmAndUpdateContainer({
			containerId: container.id,
			containerName,
			environmentId: container.environmentId,
			setLoading: (loading) => {
				actionStatus[key] = loading ? 'updating' : '';
			},
			onRefresh: () => (canRefreshUpdates() ? refreshContainers() : undefined),
			onAccepted: onUpdateAccepted
		});
	}

	async function handleRedeployContainer(container: ContainerRow) {
		const key = rowKey(container);
		openConfirmDialog({
			title: m.container_confirm_redeploy_title(),
			message: m.container_confirm_redeploy_message(),
			confirm: {
				label: m.common_redeploy(),
				destructive: false,
				action: async () => {
					actionStatus[key] = 'redeploying';
					await handleApiResultWithCallbacks({
						result: await tryCatch(containerService.redeployContainer(container.id, container.environmentId)),
						message: m.container_redeploy_failed(),
						setLoadingState: (value) => {
							actionStatus[key] = value ? 'redeploying' : '';
						},
						async onSuccess(data) {
							toast.success(m.container_redeploy_success(), activityToastOptions(extractActivityId(data)));
							await refreshContainers();
						}
					});
				}
			}
		});
	}

	return { performContainerAction, handleRemoveContainer, handleUpdateContainer, handleRedeployContainer };
}
