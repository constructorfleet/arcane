import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import { swarmService } from '#lib/services/swarm-service.js';
import { confirmAndRun } from '#lib/utils/bulk-actions.js';

type UpdateSwarmImagesOptions = {
	target: { kind: 'stack'; name: string } | { kind: 'service'; id: string };
	environmentId: string;
	setLoading: (loading: boolean) => void;
	onSuccess: () => Promise<unknown>;
};

export function confirmUpdateSwarmImages({ target, environmentId, setLoading, onSuccess }: UpdateSwarmImagesOptions) {
	const label = target.kind === 'stack' ? m.swarm_stack_update_images() : m.swarm_service_update_image();
	confirmAndRun({
		title: label,
		message: m.swarm_update_images_confirm(),
		confirmLabel: label,
		setLoading,
		run: () =>
			target.kind === 'stack'
				? swarmService.updateStackImages(target.name, environmentId)
				: swarmService.updateServiceImage(target.id, environmentId),
		failureMessage: m.swarm_update_images_failed(),
		onSuccess: async (result) => {
			if (result.updated > 0) toast.success(m.swarm_update_images_started({ count: result.updated }));
			else if (!result.skipped) toast.info(m.swarm_update_images_current());
			if (result.skipped > 0) toast.info(m.swarm_update_images_skipped({ count: result.skipped }));
			for (const warning of result.warnings ?? []) toast.warning(warning);
			await onSuccess();
		}
	});
}
