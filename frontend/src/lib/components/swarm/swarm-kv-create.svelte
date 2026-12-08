<script lang="ts">
	import { toast } from 'svelte-sonner';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import CodePanel from '#lib/components/code-panel.svelte';
	import EnvironmentDestinationSelect from '#lib/components/form/environment-destination-select.svelte';
	import KeyValueEditor, { type KeyValueRow } from '#lib/components/form/key-value-editor.svelte';
	import TextInputWithLabel from '#lib/components/form/text-input-with-label.svelte';
	import { Label } from '#lib/components/ui/label/index.js';
	import { ResourceDetailLayout } from '#lib/layouts/index.js';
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

	import StackSecretEditor from './stack-secret-editor.svelte';

	let {
		backUrl,
		resource,
		environmentId = $bindable(),
		environments,
		onSaved
	}: {
		backUrl: string;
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
		if (!canManage || submitting) return;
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

<ResourceDetailLayout title={resource.createLabel()} icon={resource.icon} {backUrl} subtitle={resource.subtitle()}>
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
			<StackSecretEditor
				label={m.value()}
				revealLabel={m.enter_secret_value()}
				filePath={name}
				loadValue={async () => data}
				onChange={canManage && !submitting ? (value) => (data = value) : undefined}
			/>
			<p class="text-xs text-muted-foreground">{m.swarm_secrets_value_help()}</p>
		{/if}
		{#if canManage}
			<div class="flex justify-end">
				<ArcaneButton action="create" type="submit" customLabel={resource.createLabel()} loading={submitting} />
			</div>
		{/if}
	</form>
</ResourceDetailLayout>
