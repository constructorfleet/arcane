<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { PlayIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { stackSourceOwnsService } from '#lib/utils/stack-resource-source.js';

	import { bringUpStack, confirmOwningStackDeploy } from '../../stacks/stack-actions.js';

	let {
		service,
		environmentId,
		onDeployed
	}: {
		service: { id: string; name: string; stackName?: string | null; labels?: Record<string, string> };
		environmentId: string;
		onDeployed: () => Promise<unknown>;
	} = $props();

	const independent = $derived(!!service.labels?.['app.getarcane.swarm.service-source']);
	const name = $derived(service.stackName || service.name);
	const key = $derived(
		service.stackName && service.name.startsWith(service.stackName + '_')
			? service.name.slice(service.stackName.length + 1)
			: service.name
	);
	const allowed = $derived(
		hasPermission('swarm-stacks:update', environmentId) && hasPermission('swarm-stacks:read', environmentId)
	);
	const query = createQuery(() => ({
		queryKey: [...queryKeys.swarm.stackSource(environmentId, name), independent],
		queryFn: () =>
			service.stackName
				? swarmService.getStackSource(name, environmentId)
				: swarmService.getIndependentServiceSource(name, environmentId),
		enabled: allowed && !!name,
		retry: false
	}));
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
				onSuccess: onDeployed,
				setLoading: () => {}
			});
		if (service.stackName) confirmOwningStackDeploy(name, run);
		else void run();
	}
</script>

{#if allowed && ownsSavedSource}
	<DropdownMenu.Item onclick={deploy}>
		<PlayIcon class="size-4" />{m.deploy_saved_source()}
	</DropdownMenu.Item>
{/if}
