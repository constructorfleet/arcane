<script lang="ts">
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SwarmStackContinuousDeployment } from '#lib/types/swarm.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	let { name, environmentId }: { name: string; environmentId: string } = $props();
	let open = $state(false);
	let policy = $state<SwarmStackContinuousDeployment>();
	let busy = $state(false);
	let error = $state('');

	async function show() {
		open = true;
		policy = undefined;
		error = '';
		busy = true;
		try {
			policy = await swarmService.getContinuousDeployment(name, environmentId);
		} catch (cause) {
			error = extractApiErrorMessage(cause);
		} finally {
			busy = false;
		}
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!policy || busy) return;
		busy = true;
		error = '';
		try {
			await swarmService.setContinuousDeployment(name, environmentId, policy);
			open = false;
			toast.success(m.swarm_continuous_deployment_saved());
		} catch (cause) {
			error = extractApiErrorMessage(cause);
		} finally {
			busy = false;
		}
	}
</script>

<ArcaneButton action="base" tone="outline" customLabel={m.swarm_continuous_deployment()} onclick={show} />
<Dialog.Root bind:open>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{m.swarm_continuous_deployment()}</Dialog.Title>
			<Dialog.Description>{m.swarm_continuous_deployment_description()}</Dialog.Description>
		</Dialog.Header>
		<form class="space-y-4" onsubmit={save}>
			{#if policy}
				<div class="flex items-center gap-2">
					<input id="stack-deploy-enabled" type="checkbox" bind:checked={policy.enabled} disabled={busy} />
					<Label for="stack-deploy-enabled">{m.swarm_continuous_deployment_enabled()}</Label>
				</div>
				<div class="space-y-2">
					<Label for="stack-deploy-interval">{m.swarm_continuous_deployment_interval()}</Label>
					<Input
						id="stack-deploy-interval"
						type="number"
						min={1}
						max={1440}
						bind:value={policy.intervalMinutes}
						disabled={busy}
						required
					/>
				</div>
				<div class="space-y-2">
					<Label for="stack-deploy-image-policy">{m.swarm_continuous_deployment_images()}</Label>
					<select
						id="stack-deploy-image-policy"
						class="h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
						bind:value={policy.resolveImage}
						disabled={busy}
					>
						<option value="always">{m.swarm_continuous_deployment_images_always()}</option>
						<option value="changed">{m.swarm_continuous_deployment_images_changed()}</option>
					</select>
				</div>
			{:else if busy}
				<p role="status">{m.common_loading()}</p>
			{/if}
			{#if error}
				<p role="alert" class="text-sm text-destructive">{error}</p>
			{/if}
			<Dialog.Footer>
				<ArcaneButton action="cancel" tone="ghost" disabled={busy} onclick={() => (open = false)} />
				<ArcaneButton action="save" type="submit" disabled={!policy} loading={busy} />
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
