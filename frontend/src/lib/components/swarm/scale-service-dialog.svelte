<script module lang="ts">
	export type ServiceScaleTarget = { id: string; environmentId: string; name: string; replicas: number };
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ResponsiveDialog } from '#lib/components/ui/responsive-dialog/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	let {
		target,
		onClose,
		onScaled
	}: {
		target: ServiceScaleTarget;
		onClose: () => void;
		onScaled: () => Promise<unknown>;
	} = $props();

	let replicas = $state<number | undefined>(untrack(() => target.replicas));
	let submitting = $state(false);
	let error = $state('');
	const valid = $derived(replicas !== undefined && Number.isSafeInteger(replicas) && replicas >= 0);

	async function scale(event: SubmitEvent) {
		event.preventDefault();
		if (!valid || replicas === undefined || submitting) return;
		const count = replicas;
		submitting = true;
		error = '';
		try {
			await swarmService.scaleService(target.id, { replicas: count }, target.environmentId);
			toast.success(m.swarm_service_scale_success({ name: target.name, replicas: count }));
			onClose();
			void onScaled();
		} catch (failure) {
			error = extractApiErrorMessage(failure) || m.swarm_service_scale_failed();
		} finally {
			submitting = false;
		}
	}
</script>

<ResponsiveDialog
	open={true}
	dismissible={!submitting}
	onOpenChange={(open) => {
		if (!open && !submitting) onClose();
	}}
	title={m.swarm_service_scale()}
	description={m.swarm_service_scale_description({ name: target.name })}
>
	<form onsubmit={scale} class="space-y-4">
		<label class="block space-y-1 text-sm">
			<span>{m.swarm_replicas()}</span>
			<Input type="number" min={0} step={1} required bind:value={replicas} disabled={submitting} />
		</label>
		<p class="text-sm text-muted-foreground">{m.swarm_service_scale_runtime_only()}</p>
		{#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
		<div class="flex justify-end gap-2">
			<ArcaneButton action="cancel" disabled={submitting} onclick={onClose} />
			<ArcaneButton action="save" customLabel={m.swarm_service_scale()} type="submit" disabled={!valid} loading={submitting} />
		</div>
	</form>
</ResponsiveDialog>
