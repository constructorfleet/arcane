<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { EditIcon, PlayIcon, RedeployIcon, UpdateIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { stackSourceOwnsService } from '#lib/utils/stack-resource-source.js';
	import { confirmUpdateSwarmImages } from '#lib/utils/swarm-image-actions.js';
	import { swarmSourceAction, swarmSourceQuery } from '#lib/utils/workload-source.js';

	import { bringUpStack, confirmOwningStackDeploy } from '../../stacks/stack-actions.js';
	import { canRollbackStackService, confirmServiceRollback } from '../service-actions.js';

	let {
		service,
		environmentId,
		fromTask = false,
		onDeployed,
		onImageUpdated,
		onRollback,
		onOpen
	}: {
		service: { id: string; name: string; stackName?: string | null; hasPreviousSpec?: boolean; labels?: Record<string, string> };
		environmentId: string;
		fromTask?: boolean;
		onDeployed?: () => Promise<unknown>;
		onImageUpdated?: () => Promise<unknown>;
		onRollback?: () => Promise<unknown>;
		onOpen: (href: string) => void;
	} = $props();

	let updatingImage = $state(false);
	let rollingBack = $state(false);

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

	const canUpdateImage = $derived(
		hasPermission('swarm-services:update', environmentId) && (independent || !!service.stackName) && ownsSavedSource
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

{#if onImageUpdated && canUpdateImage}
	<DropdownMenu.Item
		disabled={updatingImage}
		onclick={() =>
			confirmUpdateSwarmImages({
				target: { kind: 'service', id: service.id },
				environmentId,
				setLoading: (loading) => (updatingImage = loading),
				onSuccess: onImageUpdated ?? (async () => {})
			})}
	>
		<UpdateIcon class="size-4" />{m.swarm_service_update_image()}
	</DropdownMenu.Item>
{/if}

{#if onRollback && canRollbackStackService(environmentId, service.stackName, ownsSavedSource, service.hasPreviousSpec)}
	<DropdownMenu.Item
		disabled={rollingBack}
		onclick={() =>
			confirmServiceRollback({
				id: service.id,
				name: service.name,
				environmentId,
				setLoading: (loading) => (rollingBack = loading),
				onSuccess: onRollback!
			})}
	>
		<RedeployIcon class="size-4" />{m.swarm_service_rollback()}
	</DropdownMenu.Item>
{/if}
