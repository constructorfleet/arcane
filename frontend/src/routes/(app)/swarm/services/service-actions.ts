import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import { swarmService } from '#lib/services/swarm-service.js';
import { hasPermission } from '#lib/utils/auth.js';
import { confirmAndRun } from '#lib/utils/bulk-actions.js';

type ServiceActionOptions = {
	id: string;
	name: string;
	environmentId: string;
	setLoading: (loading: boolean) => void;
	onSuccess: () => Promise<unknown>;
};

export function confirmForceUpdateService({ id, name, environmentId, setLoading, onSuccess }: ServiceActionOptions) {
	confirmAndRun({
		title: m.swarm_service_force_update(),
		message: m.swarm_service_force_update_confirm({ name }),
		confirmLabel: m.swarm_service_force_update_short(),
		setLoading,
		run: () => swarmService.forceUpdateService(id, environmentId),
		failureMessage: m.swarm_service_force_update_failed({ name }),
		onSuccess: async () => {
			toast.success(m.swarm_service_force_update_started({ name }));
			await onSuccess();
		}
	});
}

export function canRollbackStackService(
	environmentId: string,
	stackName: string | null | undefined,
	ownsSavedSource: boolean,
	hasPreviousSpec?: boolean
): boolean {
	return !!stackName && ownsSavedSource && !!hasPreviousSpec && hasPermission('swarm-services:update', environmentId);
}

export function confirmServiceRollback({ id, name, environmentId, setLoading, onSuccess }: ServiceActionOptions) {
	confirmAndRun({
		title: m.swarm_service_rollback_title(),
		message: m.swarm_service_rollback_confirm({ name }),
		confirmLabel: m.swarm_service_rollback(),
		setLoading,
		run: () => swarmService.rollbackService(id, environmentId),
		failureMessage: m.swarm_service_rollback_failed({ name }),
		onSuccess: async () => {
			toast.success(m.swarm_service_rollback_success({ name }));
			await onSuccess();
		}
	});
}
