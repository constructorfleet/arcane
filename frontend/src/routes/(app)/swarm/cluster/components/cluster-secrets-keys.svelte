<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import RequestFailure from '#lib/components/states/request-failure.svelte';
	import * as Card from '#lib/components/ui/card/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	let { clusterId, environmentId }: { clusterId: string; environmentId: string } = $props();
	const keys = createQuery(() => ({
		queryKey: ['swarm', 'sops-keys', clusterId, environmentId],
		queryFn: () => swarmService.listClusterSopsKeys(environmentId)
	}));
	let identity = $state('');
	let saving = $state(false);
	let saveError = $state('');

	async function addKey(event: SubmitEvent) {
		event.preventDefault();
		if (!identity.trim() || saving) return;
		saving = true;
		saveError = '';
		try {
			await swarmService.addClusterSopsKey(environmentId, identity.trim());
			await keys.refetch();
		} catch (cause) {
			saveError = extractApiErrorMessage(cause);
		} finally {
			saving = false;
			identity = '';
		}
	}
</script>

<Card.Root>
	<Card.Header>
		<Card.Title>{m.swarm_cluster_sops_recipients()}</Card.Title>
		<Card.Description class="break-all">{clusterId}</Card.Description>
	</Card.Header>
	<Card.Content>
		<div class="grid gap-4">
			{#if keys.isPending}
				<p class="text-sm text-muted-foreground">{m.common_loading()}</p>
			{:else if keys.isError}
				<RequestFailure title={m.error_load_cluster_keys()} error={keys.error} onRetry={() => keys.refetch()} />
			{:else if keys.data.length}
				<ul class="space-y-1 text-sm">
					{#each keys.data as recipient (recipient)}
						<li><code class="break-all">{recipient}</code></li>
					{/each}
				</ul>
			{:else}
				<p class="text-sm text-muted-foreground">{m.swarm_cluster_sops_empty()}</p>
			{/if}
			<form class="flex flex-wrap items-end gap-2" onsubmit={addKey}>
				<label class="grid w-full max-w-md gap-2">
					<span>{m.swarm_cluster_sops_key()}</span>
					<Input type="password" bind:value={identity} autocomplete="new-password" disabled={saving} />
				</label>
				<ArcaneButton
					action="save"
					customLabel={m.swarm_cluster_sops_add()}
					type="submit"
					disabled={!identity.trim()}
					loading={saving}
				/>
			</form>
			{#if saveError}<RequestFailure title={m.error_save_cluster_keys()} error={saveError} variant="destructive-subtle" />{/if}
		</div>
	</Card.Content>
</Card.Root>
