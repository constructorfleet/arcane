import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import { swarmService } from '#lib/services/swarm-service.js';
import { confirmAndRun } from '#lib/utils/bulk-actions.js';

type ForceUpdateServiceOptions = {
	id: string;
	name: string;
	environmentId: string;
	setLoading: (loading: boolean) => void;
	onSuccess: () => Promise<unknown>;
};

export function confirmForceUpdateService({ id, name, environmentId, setLoading, onSuccess }: ForceUpdateServiceOptions) {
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
