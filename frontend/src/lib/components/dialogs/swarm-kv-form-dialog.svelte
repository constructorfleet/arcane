<script lang="ts">
	import { toast } from 'svelte-sonner';

	import CodePanel from '#lib/components/code-panel.svelte';
	import EnvironmentDestinationSelect from '#lib/components/form/environment-destination-select.svelte';
	import KeyValueEditor, { type KeyValueRow } from '#lib/components/form/key-value-editor.svelte';
	import TextInputWithLabel from '#lib/components/form/text-input-with-label.svelte';
	import SheetFooterActions from '#lib/components/sheets/sheet-footer-actions.svelte';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { swarmService } from '#lib/services/swarm-service.js';
	import type { EnvironmentRef } from '#lib/stores/environment.store.svelte.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { keyValueRowsToRecord } from '#lib/utils/form-parsers.js';
	import { preventDefault } from '#lib/utils/settings.svelte.js';
	import { encodeTextToBase64, type SwarmKvResource } from '#lib/utils/swarm-kv.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { detectWorkspaceFileLanguage } from '#lib/utils/workspace-files.js';

	let {
		open = $bindable(false),
		resource,
		environmentId = $bindable(),
		environments,
		onSaved
	}: {
		open: boolean;
		resource: SwarmKvResource;
		environmentId: string;
		environments?: EnvironmentRef[];
		onSaved: () => Promise<void>;
	} = $props();

	const isSecret = $derived(resource.kind === 'secrets');
	const canManage = $derived(hasPermission(resource.permissions.create, environmentId));

	let name = $state('');
	let data = $state('');
	let labels = $state<KeyValueRow[]>([]);
	let submitting = $state(false);

	async function handleSubmit() {
		const trimmedName = name.trim();
		if (!trimmedName) {
			toast.error(resource.nameRequired());
			return;
		}
		submitting = true;
		await handleApiResultWithCallbacks({
			result: await tryCatch(
				swarmService.createKvItem(
					resource.kind,
					{
						spec: {
							Name: trimmedName,
							Labels: keyValueRowsToRecord(labels),
							Data: encodeTextToBase64(data)
						}
					},
					environmentId
				)
			),
			message: resource.createFailed(),
			setLoadingState: (value) => (submitting = value),
			onSuccess: async () => {
				toast.success(resource.createSuccess(trimmedName));
				await onSaved();
			}
		});
	}
</script>

<ResponsiveDialog.Root
	bind:open
	variant="dialog"
	title={resource.createLabel()}
	description={resource.subtitle()}
	contentClass="sm:max-w-150"
>
	<form onsubmit={preventDefault(handleSubmit)} class="grid gap-4 py-6">
		<EnvironmentDestinationSelect
			bind:value={environmentId}
			permission={resource.permissions.create}
			{environments}
			variant="field"
		/>
		<TextInputWithLabel
			id="swarm-kv-name"
			label={m.common_name()}
			placeholder={resource.namePlaceholder()}
			bind:value={name}
			disabled={submitting || !canManage}
			required
		/>

		<div class="space-y-2.5">
			<div>
				<Label>{m.common_labels()}</Label>
				<p class="mt-0.5 text-xs text-muted-foreground">{m.common_labels_description({ resource: resource.resource() })}</p>
			</div>
			<KeyValueEditor
				bind:rows={labels}
				keyPlaceholder={m.swarm_secrets_label_key_placeholder()}
				valuePlaceholder={m.swarm_secrets_label_value_placeholder()}
				addLabel={m.add_label()}
				disabled={submitting || !canManage}
			/>
		</div>

		{#if !isSecret}
			<CodePanel
				title={m.swarm_configs_content_label()}
				language={detectWorkspaceFileLanguage(name, data)}
				validationMode="none"
				bind:value={data}
				autoHeight
				readOnly={submitting || !canManage}
			/>
		{:else}
			<div class="space-y-2.5">
				<Label for="swarm-kv-data">{m.value()}</Label>
				<Textarea
					id="swarm-kv-data"
					rows={6}
					mono
					size="sm"
					bind:value={data}
					placeholder={m.swarm_secrets_data_placeholder()}
					readonly={!canManage}
					disabled={submitting}
				/>
				<p class="text-xs text-muted-foreground">{m.swarm_secrets_value_help()}</p>
			</div>
		{/if}
	</form>

	{#snippet footer()}
		<SheetFooterActions
			bind:open
			cancelDisabled={submitting}
			showSubmit={canManage}
			submitAction="create"
			onSubmit={handleSubmit}
			submitDisabled={submitting}
			submitLoading={submitting}
			submitLabel={resource.createLabel()}
		/>
	{/snippet}
</ResponsiveDialog.Root>
