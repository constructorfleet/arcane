<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import PageCard from '#lib/components/resource-detail/page-card.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { SwarmStackDeploymentRule } from '#lib/types/swarm.js';

	let {
		environmentId,
		action,
		name,
		returnTo,
		manualRelease,
		existingRules,
		rulesError,
		onComplete
	}: {
		environmentId: string;
		action: 'add' | 'edit' | 'remove';
		name: string;
		returnTo: string;
		manualRelease: boolean;
		existingRules?: SwarmStackDeploymentRule[];
		rulesError?: string;
		onComplete: () => Promise<void>;
	} = $props();
	const eligible = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'saved-stacks-for-deployment'],
		enabled: action === 'add',
		queryFn: async () => {
			const names: string[] = [];
			let start = 0;
			while (true) {
				const result = await swarmService.getStacks({ pagination: { page: start + 1, limit: 100 } }, environmentId);
				names.push(...result.data.filter((stack) => stack.hasSource).map((stack) => stack.name));
				if (!result.pagination.hasNextPage && start + 1 >= result.pagination.totalPages) return names;
				start += 1;
			}
		}
	}));
	const policy = createQuery(() => ({
		queryKey: ['swarm', environmentId, 'deployment-rule', name],
		queryFn: () => swarmService.getContinuousDeployment(name, environmentId),
		enabled: action === 'edit'
	}));
	const available = $derived(
		(eligible.data ?? []).filter((stack) => !existingRules?.some(({ stackName }) => stack === stackName))
	);
	let picked = $state('');
	let interval = $state<number | undefined>(5);
	let unit = $state<'minutes' | 'hours'>('minutes');
	let images = $state<'always' | 'changed'>('always');
	let enabled = $state(true);
	let loaded = $state(false);
	let busy = $state(false);
	let error = $state('');

	$effect(() => {
		if (!loaded && action === 'edit' && policy.data) {
			const minutes = policy.data.intervalMinutes;
			unit = minutes % 60 === 0 ? 'hours' : 'minutes';
			interval = unit === 'hours' ? minutes / 60 : minutes;
			images = policy.data.resolveImage;
			enabled = policy.data.enabled;
			loaded = true;
		}
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		const stack = name || picked;
		if (busy || !stack) return;
		busy = true;
		error = '';
		try {
			if (action === 'remove') await swarmService.removeContinuousDeployment(stack, environmentId);
			else if (interval !== undefined) {
				await swarmService.setContinuousDeployment(stack, environmentId, {
					enabled: enabled && !manualRelease,
					intervalMinutes: interval * (unit === 'hours' ? 60 : 1),
					resolveImage: images
				});
			}
			await onComplete();
		} catch (reason) {
			error = reason instanceof Error ? reason.message : m.common_unknown();
		} finally {
			busy = false;
		}
	}

	const title = $derived(
		action === 'edit'
			? m.deployment_rule_edit_heading()
			: action === 'add'
				? m.deployment_rule_add_heading()
				: m.deployment_rule_remove()
	);
</script>

<main class="space-y-4">
	<div class="flex flex-wrap items-center gap-3">
		<ArcaneButton action="base" tone="outline" customLabel={m.common_back()} href={returnTo} />
		<h1 class="text-2xl font-semibold">{title}</h1>
	</div>
	<div class="max-w-xl">
		<PageCard title={m.swarm_continuous_deployment()}>
			<form class="space-y-4" onsubmit={submit}>
				{#if action === 'remove'}
					<p>{m.deployment_rule_remove_message({ stack: name })}</p>
				{:else if action === 'edit' && policy.isError}
					<p role="alert">{policy.error.message}</p>
				{:else if action === 'edit' && !loaded}
					<p role="status">{m.common_loading()}</p>
				{:else if action === 'add' && (eligible.isError || rulesError)}
					<p role="alert">{eligible.error?.message ?? rulesError}</p>
				{:else if action === 'add' && (eligible.isPending || !existingRules)}
					<p role="status">{m.common_loading()}</p>
				{:else}
					{#if name}
						<div>
							<p class="text-sm text-muted-foreground">{m.swarm_stack()}</p>
							<p class="font-medium">{name}</p>
						</div>
					{:else}
						<label class="grid gap-2 text-sm">
							{m.swarm_stack()}
							<select class="rounded-md border bg-background p-2" bind:value={picked} required>
								<option value="" disabled>{m.deployment_rule_select_stack()}</option>
								{#each available as stack (stack)}<option value={stack}>{stack}</option>{/each}
							</select>
						</label>
					{/if}
					<div class="space-y-2">
						<label for="deployment-interval" class="text-sm">{m.deployment_rule_every()}</label>
						<div class="flex gap-2">
							<input
								id="deployment-interval"
								class="rounded-md border bg-background p-2"
								type="number"
								required
								min="1"
								max={unit === 'hours' ? 24 : 1440}
								bind:value={interval}
							/>
							<select class="rounded-md border bg-background p-2" aria-label={m.deployment_rule_unit()} bind:value={unit}>
								<option value="minutes">{m.deployment_rule_minutes()}</option>
								<option value="hours">{m.deployment_rule_hours()}</option>
							</select>
						</div>
					</div>
					<label class="grid gap-2 text-sm">
						{m.deployment_rule_resolve_image()}
						<select class="rounded-md border bg-background p-2" bind:value={images}>
							<option value="always">{m.deployment_rule_always()}</option>
							<option value="changed">{m.deployment_rule_changed()}</option>
						</select>
					</label>
					<label class="flex items-center gap-2 text-sm">
						<input type="checkbox" bind:checked={enabled} disabled={manualRelease} />
						{m.swarm_continuous_deployment_enabled()}
					</label>
					{#if action === 'add' && !available.length}<p>{m.deployment_rule_no_eligible()}</p>{/if}
				{/if}
				{#if error}<p role="alert">{error}</p>{/if}
				<div class="flex gap-2">
					<ArcaneButton
						type="submit"
						action={action === 'remove' ? 'remove' : 'save'}
						customLabel={action === 'remove' ? m.deployment_rule_remove() : m.deployment_rule_save()}
						disabled={busy ||
							(action === 'edit' && !loaded) ||
							(action === 'add' && (!existingRules || !available.includes(name || picked) || manualRelease))}
					/>
					<ArcaneButton action="base" tone="outline" customLabel={m.common_cancel()} href={returnTo} />
				</div>
			</form>
		</PageCard>
	</div>
</main>
