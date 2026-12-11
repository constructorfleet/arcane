import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { toast } from 'svelte-sonner';

import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
import { m } from '#lib/paraglide/messages.js';
import { swarmService } from '#lib/services/swarm-service.js';
import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import { confirmAndRun } from '#lib/utils/bulk-actions.js';
import { resourceDetailHref } from '#lib/utils/resource-navigation.js';
import { tryCatch } from '#lib/utils/try-catch.js';

type StackActionOptions = {
	name: string;
	environmentId: string;
	serviceSource?: boolean;
	setLoading: (loading: boolean) => void;
	onSuccess: () => Promise<unknown>;
};

export async function bringUpStack({
	name,
	environmentId,
	serviceSource,
	setLoading,
	onSuccess
}: StackActionOptions): Promise<void> {
	setLoading(true);
	await handleApiResultWithCallbacks({
		result: await tryCatch(swarmService.upStack(name, environmentId, serviceSource)),
		message: serviceSource ? m.failed_to_deploy_saved_service({ name }) : m.failed_to_bring_up_stack({ name }),
		setLoadingState: setLoading,
		onSuccess: async () => {
			toast.success(serviceSource ? m.saved_service_deployed({ name }) : m.stack_brought_up({ name }));
			await onSuccess();
		}
	});
}

export function bringDownStack({ name, environmentId, serviceSource, setLoading, onSuccess }: StackActionOptions): void {
	confirmAndRun({
		title: m.bring_down_stack(),
		message: m.bring_down_stack_confirm_message(),
		confirmLabel: m.common_down(),
		destructive: true,
		setLoading,
		run: () => swarmService.downStack(name, environmentId, serviceSource),
		failureMessage: m.failed_to_bring_down_stack({ name }),
		onSuccess: async () => {
			toast.success(m.stack_brought_down({ name }));
			await onSuccess();
		}
	});
}

export function confirmOwningStackDeploy(name: string, run: () => Promise<void>, saveChanges = false): void {
	const label = saveChanges ? m.projects_save_and_deploy() : m.deploy_saved_source();
	openConfirmDialog({
		title: label,
		message: saveChanges ? m.swarm_save_deploy_owning_stack_confirm({ name }) : m.swarm_deploy_owning_stack_confirm({ name }),
		confirm: { label, action: run }
	});
}

export function canPruneStackFiles(environmentId: string): boolean {
	return (
		hasPermission('swarm-stacks:update', environmentId) &&
		hasPermission('swarm-configs:delete', environmentId) &&
		hasPermission('swarm-secrets:delete', environmentId)
	);
}

export function confirmPruneStackFiles({ name, environmentId, setLoading, onSuccess }: StackActionOptions): void {
	const search = new URLSearchParams({ env: environmentId });
	const reportHref = resourceDetailHref(resolve(`/(app)/swarm/stacks/[name]/prune-report?${search}`, { name }));
	confirmAndRun({
		title: m.swarm_stack_prune_file_versions(),
		message: m.swarm_stack_prune_file_versions_message(),
		confirmLabel: m.swarm_stack_prune_file_versions(),
		destructive: true,
		setLoading,
		run: () => swarmService.pruneStackFileVersions(name, environmentId),
		failureMessage: m.swarm_stack_prune_file_versions_failed(),
		onSuccess: async (stackPruneReport) => {
			await onSuccess();
			await goto(reportHref, { state: { stackPruneReport } });
		}
	});
}
