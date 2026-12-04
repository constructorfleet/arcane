<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { EditIcon, PlayIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { stackSourceOwnsService } from '#lib/utils/stack-resource-source.js';
	import { swarmSourceAction, swarmSourceQuery } from '#lib/utils/workload-source.js';

	import { bringUpStack, confirmOwningStackDeploy } from '../../stacks/stack-actions.js';

	let {
		service,
		environmentId,
		fromTask = false,
		onDeployed,
		onOpen
	}: {
		service: { id: string; name: string; stackName?: string | null; labels?: Record<string, string> };
		environmentId: string;
		fromTask?: boolean;
		onDeployed?: () => Promise<unknown>;
		onOpen: (href: string) => void;
	} = $props();

	const taskService = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'source-owner-service', service.id],
		queryFn: () => swarmService.getService(service.id, environmentId),
		enabled: fromTask && !service.stackName && hasPermission('swarm-services:read', environmentId),
		retry: false
	}));
	const taskLabels = $derived(taskService.data?.spec['Labels'] as Record<string, string> | undefined);
	const independent = $derived(!!(service.labels ?? taskLabels)?.['app.getarcane.swarm.service-source']);
	const name = $derived(service.stackName || service.name);
	const key = $derived(
		service.stackName && service.name.startsWith(service.stackName + '_')
			? service.name.slice(service.stackName.length + 1)
			: service.name
	);
	const allowed = $derived(
		hasPermission('swarm-stacks:update', environmentId) && hasPermission('swarm-stacks:read', environmentId)
	);
	const owner = $derived({ ...service, independent });
	const query = createQuery(() => {
		const options = swarmSourceQuery(owner, environmentId);
		return { ...options, enabled: options.enabled && (!taskService.isEnabled || taskService.isSuccess) };
	});
	const sourceAction = $derived(swarmSourceAction({ owner, environmentId, source: query.data, error: query.error, fromTask }));
	const ownsSavedSource = $derived(
		!!query.data &&
			stackSourceOwnsService(query.data, {
				id: service.id,
				key,
				standalone: !service.stackName,
				independent
			})
	);

	function deploy() {
		const run = () =>
			bringUpStack({
				name,
				environmentId,
				serviceSource: query.data?.serviceSource || undefined,
				onSuccess: onDeployed ?? (async () => {}),
				setLoading: () => {}
			});
		if (service.stackName) confirmOwningStackDeploy(name, run);
		else void run();
	}
</script>

{#if sourceAction}
	<DropdownMenu.Separator />
	<DropdownMenu.Item onclick={() => onOpen(sourceAction.href)}>
		<EditIcon class="size-4" />{sourceAction.label}
	</DropdownMenu.Item>
{/if}
{#if onDeployed && allowed && ownsSavedSource}
	<DropdownMenu.Item onclick={deploy}>
		<PlayIcon class="size-4" />{m.deploy_saved_source()}
	</DropdownMenu.Item>
{/if}
